package service

import "os"

// Good only reads.
func Good(root *os.Root) error {
	if _, err := os.ReadFile("a"); err != nil {
		return err
	}
	f, err := os.Open("b")
	if err != nil {
		return err
	}
	_ = f.Close()
	g, err := os.OpenFile("c", os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	_ = g.Close()
	h, err := root.Open("d")
	if err != nil {
		return err
	}
	_ = h.Close()
	_ = os.Remove("scratch") //plumblint:ignore repowrite removes our own scratch file in the temp directory
	return nil
}
