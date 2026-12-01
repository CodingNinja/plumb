package activity

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// KeepTranscriptCopy writes src to dir/<id>.jsonl, owner-only, line by line through redact (so the copy holds no
// secret the rows do not), for Session review's "Keep a copy". It writes a temporary file and renames it, so a
// failed copy leaves nothing behind. It returns the copy's path.
func KeepTranscriptCopy(dir, id string, src io.Reader, redact func(string) string) (string, error) {
	if dir == "" || id == "" || filepath.Base(id) != id {
		return "", errors.New("activity: keep a copy: need a folder and a plain id")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("activity: keep a copy: %w", err)
	}
	tmp, err := os.CreateTemp(dir, id+".*.tmp")
	if err != nil {
		return "", fmt.Errorf("activity: keep a copy: %w", err)
	}
	defer os.Remove(tmp.Name()) // a no-op after the rename
	if err := copyLines(tmp, src, redact); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("activity: keep a copy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("activity: keep a copy: %w", err)
	}
	dst := filepath.Join(dir, id+".jsonl")
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", fmt.Errorf("activity: keep a copy: %w", err)
	}
	return dst, nil
}

func copyLines(dst io.Writer, src io.Reader, redact func(string) string) error {
	w := bufio.NewWriter(dst)
	br := bufio.NewReaderSize(src, 1<<20)
	for {
		line, rerr := br.ReadString('\n')
		if line != "" {
			if _, err := w.WriteString(redact(line)); err != nil {
				return err
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	return w.Flush()
}

// RemoveTranscriptCopy deletes a kept copy (an import that failed after writing it).
func RemoveTranscriptCopy(path string) error {
	if path == "" {
		return nil
	}
	return os.Remove(path)
}
