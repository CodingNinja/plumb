package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/server"
)

// peerCheckMode resolves server.peer_check for the local door: the stored value in settings.json, then the
// environment (PLUMB_SETTING_SERVER_PEER_CHECK), then -setting flags, then the organisation policy file. A value
// that does not validate is ignored and the lower layer wins; the default is warn.
func peerCheckMode(logger *slog.Logger, dataDir string, flags []string) server.PeerCheckMode {
	layers := []cs.Layer{{Source: cs.SourceUser, Values: readServiceValues(dataDir, datadir.SettingsName)}}
	env, err := cs.EnvLayer(cs.ScopeService, os.Environ())
	if err != nil {
		logger.Warn("environment settings ignored", slog.Any("error", err))
	}
	fl, err := cs.FlagLayer(cs.ScopeService, flags)
	if err != nil {
		logger.Warn("-setting flags ignored", slog.Any("error", err))
	}
	layers = append(layers, env, fl, cs.Layer{Source: cs.SourcePolicy, Values: readServiceValues(dataDir, datadir.PolicyName)})
	for _, v := range cs.Resolve(cs.ScopeService, layers...) {
		if v.Key != cs.ServerPeerCheck {
			continue
		}
		s, _ := v.Value.(string)
		m, err := server.ParsePeerCheckMode(s)
		if err != nil {
			logger.Warn("ignoring the peer check setting, using warn", slog.Any("error", err))
		}
		return m
	}
	return server.PeerCheckWarn
}

// readServiceValues reads the service values of settings.json or policy.json;
// a missing or unreadable file has none.
func readServiceValues(dataDir, name string) map[string]any {
	b, err := os.ReadFile(filepath.Join(dataDir, name))
	if err != nil {
		return nil
	}
	var f struct {
		Service map[string]any `json:"service"`
	}
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	return cs.Normalise(f.Service)
}
