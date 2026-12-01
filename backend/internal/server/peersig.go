package server

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
)

// PeerCheckMode is how strictly the local door checks the code signature of the program on the other end of the
// socket (decisions/fp-57-peer-policy.md). The uid check always runs; the mode only governs the signature check.
type PeerCheckMode string

// The peer check modes. Warn is this release's default: a caller that fails the rule is logged by path and still
// served. Strict closes it. Off skips the signature check.
const (
	PeerCheckOff    PeerCheckMode = "off"
	PeerCheckWarn   PeerCheckMode = "warn"
	PeerCheckStrict PeerCheckMode = "strict"
)

// PeerCheckSetting is the settings key of the mode; its environment override is PLUMB_SETTING_SERVER_PEER_CHECK.
const PeerCheckSetting = "server.peer_check"

const peerCheckEnv = "PLUMB_SETTING_SERVER_PEER_CHECK"

// ErrPeerUnsigned is a same-user caller whose code is not signed by the same developer as plumbd. Its text is the
// close reason the refused client sees.
var ErrPeerUnsigned = errors.New("Plumb only talks to apps signed by the same developer")

// ParsePeerCheckMode reads a mode; empty is warn.
func ParsePeerCheckMode(s string) (PeerCheckMode, error) {
	switch m := PeerCheckMode(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return PeerCheckWarn, nil
	case PeerCheckOff, PeerCheckWarn, PeerCheckStrict:
		return m, nil
	}
	return PeerCheckWarn, fmt.Errorf("%s must be off, warn or strict, not %q", PeerCheckSetting, s)
}

// PeerCheckModeFromEnv reads the mode from PLUMB_SETTING_SERVER_PEER_CHECK; unset or malformed is warn.
func PeerCheckModeFromEnv(logger *slog.Logger) PeerCheckMode {
	m, err := ParsePeerCheckMode(os.Getenv(peerCheckEnv))
	if err != nil && logger != nil {
		logger.Warn("ignoring the peer check setting, using warn", slog.Any("error", err))
	}
	return m
}

// CodeIdentity is what a code signature says about a program.
type CodeIdentity struct {
	Path   string // the program's file, for the log line
	Signed bool   // the signature is present and valid
	AdHoc  bool   // signed without a developer identity (a local development build)
	TeamID string // the developer's Team Identifier; empty when ad-hoc or unsigned
}

// PeerProcess identifies the process on the other end of the socket. PID and Version (the pid version, which changes
// on every exec) key the cache; Token is the macOS audit token the verifier asks the system about.
type PeerProcess struct {
	PID     int32
	Version uint32
	Token   [8]uint32
}

// CodeVerifier reads code signatures. The darwin cgo build uses the Security framework; tests use a fake.
type CodeVerifier interface {
	Self() (CodeIdentity, error)
	Peer(p PeerProcess) (CodeIdentity, error)
}

// SamePublisher is the rule (decisions/fp-57-peer-policy.md). The peer must be validly signed. When plumbd carries a
// Team Identifier, the peer must carry the same one, so ad-hoc peers are refused. When plumbd itself is ad-hoc or
// unsigned (a development build), any validly signed peer is accepted, ad-hoc included.
func SamePublisher(self, peer CodeIdentity) error {
	if !peer.Signed {
		return fmt.Errorf("%w: %s is not validly signed", ErrPeerUnsigned, peerName(peer))
	}
	if self.TeamID == "" {
		return nil
	}
	if peer.AdHoc || peer.TeamID != self.TeamID {
		team := peer.TeamID
		if team == "" {
			team = "none"
		}
		return fmt.Errorf("%w: %s has team %s, plumbd has %s", ErrPeerUnsigned, peerName(peer), team, self.TeamID)
	}
	return nil
}

func peerName(id CodeIdentity) string {
	if id.Path == "" {
		return "the caller"
	}
	return id.Path
}

type peerKey struct {
	pid     int32
	version uint32
}

const peerCacheMax = 256

// signatureCheck applies the mode and the rule, caching each process's verdict by pid and pid version.
type signatureCheck struct {
	mode     PeerCheckMode
	verifier CodeVerifier
	logger   *slog.Logger
	self     CodeIdentity
	selfOK   bool

	mu    sync.Mutex
	cache map[peerKey]error
}

func newSignatureCheck(mode PeerCheckMode, v CodeVerifier, logger *slog.Logger) *signatureCheck {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	sc := &signatureCheck{mode: mode, verifier: v, logger: logger, cache: map[peerKey]error{}}
	switch {
	case mode == PeerCheckOff:
		logger.Info("Plumb isn't checking app signatures (" + PeerCheckSetting + " is off): any program you run can talk to it")
	case v == nil:
		sc.mode = PeerCheckOff
		logger.Info("This build of Plumb can't check app signatures, so it only checks that callers run as you")
	default:
		self, err := v.Self()
		if err != nil {
			logger.Warn("Plumb couldn't read its own signature, so it accepts any signed caller", slog.Any("error", err))
		}
		sc.self, sc.selfOK = self, err == nil
		if sc.self.TeamID == "" {
			logger.Info("Plumb is a development build (not signed by a developer), so it accepts any signed caller")
		}
	}
	return sc
}

// active reports whether the check needs the peer's process.
func (sc *signatureCheck) active() bool { return sc != nil && sc.mode != PeerCheckOff }

// check returns nil to serve the peer, or an error wrapping ErrPeerUnsigned in strict mode.
func (sc *signatureCheck) check(p PeerProcess) error {
	if !sc.active() {
		return nil
	}
	k := peerKey{p.PID, p.Version}
	sc.mu.Lock()
	verdict, hit := sc.cache[k]
	sc.mu.Unlock()
	if !hit {
		verdict = sc.verify(p)
		if p.PID == 0 {
			return sc.enforce(verdict)
		}
		sc.mu.Lock()
		if len(sc.cache) >= peerCacheMax {
			clear(sc.cache)
		}
		sc.cache[k] = verdict
		sc.mu.Unlock()
	}
	return sc.enforce(verdict)
}

func (sc *signatureCheck) enforce(verdict error) error {
	if verdict == nil || sc.mode != PeerCheckStrict {
		return nil
	}
	return verdict
}

// verify reads the peer's signature and applies the rule; in warn mode it logs a failure, once per process.
func (sc *signatureCheck) verify(p PeerProcess) error {
	peer, err := sc.verifier.Peer(p)
	var verdict error
	if err != nil {
		verdict = fmt.Errorf("%w: can't read the signature of process %d: %w", ErrPeerUnsigned, p.PID, err)
	} else {
		verdict = SamePublisher(sc.self, peer)
	}
	if verdict == nil {
		return nil
	}
	if sc.mode == PeerCheckStrict {
		sc.logger.Warn("Plumb refused a program that isn't signed by the same developer",
			slog.String("caller", peerName(peer)), slog.Int("pid", int(p.PID)), slog.Any("reason", verdict))
	} else {
		sc.logger.Warn("A program that isn't signed by the same developer as Plumb connected; it's allowed for now (set "+
			PeerCheckSetting+" to strict to refuse it)",
			slog.String("caller", peerName(peer)), slog.Int("pid", int(p.PID)), slog.Any("reason", verdict))
	}
	return verdict
}
