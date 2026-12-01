package service

import (
	"io/ioutil"
	"os"
)

// Bad writes in every way the analyzer knows.
func Bad(root *os.Root) error {
	_ = os.WriteFile("a", nil, 0o644)                       // want `os.WriteFile writes to the file system`
	_, _ = os.Create("b")                                   // want `os.Create writes to the file system`
	_ = os.Remove("c")                                      // want `os.Remove writes to the file system`
	_ = os.MkdirAll("d", 0o755)                             // want `os.MkdirAll writes to the file system`
	_, _ = os.OpenFile("e", os.O_RDWR, 0)                   // want `os.OpenFile writes to the file system`
	_, _ = os.OpenFile("f", os.O_RDONLY|os.O_CREATE, 0o600) // want `os.OpenFile writes to the file system`
	flag := os.O_RDONLY
	_, _ = os.OpenFile("g", flag, 0)          // want `os.OpenFile writes to the file system`
	_, _ = root.Create("h")                   // want `os.Root.Create writes to the file system`
	_ = root.Remove("i")                      // want `os.Root.Remove writes to the file system`
	_ = root.WriteFile("k", nil, 0)           // want `os.Root.WriteFile writes to the file system`
	_, _ = root.OpenFile("j", os.O_WRONLY, 0) // want `os.Root.OpenFile writes to the file system`
	_ = ioutil.WriteFile("k", nil, 0o644)     // want `ioutil.WriteFile writes to the file system`
	return nil
}
