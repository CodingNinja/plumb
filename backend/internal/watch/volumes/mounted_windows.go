package volumes

import "os"

// mountedDir on Windows: an unmounted drive letter or share does not stat at all, so existence is the check.
func mountedDir(string, os.FileInfo) bool { return true }
