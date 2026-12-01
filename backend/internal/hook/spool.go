package hook

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// MaxSpoolLine is the largest line the spool takes; a single O_APPEND write of at most this size keeps concurrent
// hook processes from interleaving lines (APP_DESIGN §8.3).
const MaxSpoolLine = 64 * 1024

// ErrLineTooLong is returned for an event whose spool line would reach MaxSpoolLine.
var ErrLineTooLong = errors.New("hook: spool line too long")

// SpoolLine wraps the raw event JSON as {"v":1,"t":<ms>,"event":<raw>} on one line, newline-terminated. Raw line
// breaks outside JSON strings are insignificant, and cannot occur inside strings, so they become spaces.
func SpoolLine(raw []byte, now time.Time) []byte {
	body := bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, bytes.TrimSpace(raw))
	line := make([]byte, 0, len(body)+40)
	line = append(line, `{"v":1,"t":`...)
	line = strconv.AppendInt(line, now.UnixMilli(), 10)
	line = append(line, `,"event":`...)
	line = append(line, body...)
	return append(line, '}', '\n')
}

// AppendSpool appends one line to <dir>/<yyyy-mm-dd>.jsonl (UTC day) with a single write on an O_APPEND descriptor.
func AppendSpool(dir string, now time.Time, raw []byte) error {
	line := SpoolLine(raw, now)
	if len(line) >= MaxSpoolLine {
		return ErrLineTooLong
	}
	//plumblint:ignore repowrite the hook is the spool writer of the app-closed path; it may import nothing heavier (decisions/m0b-09-spool-in-hook.md)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	//plumblint:ignore repowrite the hook is the spool writer of the app-closed path (decisions/m0b-09-spool-in-hook.md)
	f, err := os.OpenFile(filepath.Join(dir, now.UTC().Format(time.DateOnly)+".jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600) //nolint:gosec // G304: a dated name under the data directory
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	return errors.Join(werr, f.Close())
}
