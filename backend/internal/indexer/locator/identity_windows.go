//go:build windows

package locator

import (
	"encoding/hex"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileIDInfo is FILE_ID_INFO: the volume serial number and the 128-bit file id.
type fileIDInfo struct {
	VolumeSerialNumber uint64
	FileID             [16]byte
}

// readIdentity returns the volume serial number and the 128-bit file id of path (GetFileInformationByHandleEx
// with FileIdInfo). The directory is opened with no access rights beyond reading attributes.
func readIdentity(path string) (identity, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return identity{}, err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return identity{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only handle; nothing to recover
	var info fileIDInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: FILE_ID_INFO is a plain C struct filled by the kernel
		return identity{}, err
	}
	return identity{Version: identityVersion, Dev: info.VolumeSerialNumber, ID: hex.EncodeToString(info.FileID[:])}, nil
}
