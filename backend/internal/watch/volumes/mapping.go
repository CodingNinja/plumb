package volumes

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/core/repo"
)

// Everything in this file is pure: raw facts in, a decision out. It has no build tags so that every OS tests every
// mapping.

// darwinFS is what statfs reports on macOS.
type darwinFS struct {
	TypeName string // f_fstypename
	Flags    uint32 // f_flags
	MountOn  string // f_mntonname
}

// Mount flags from <sys/mount.h>.
const (
	mntRootFS uint32 = 0x00004000
	mntLocal  uint32 = 0x00001000
)

// darwinNetworkTypes are file system types that are never local: network file systems. FUSE types are matched by
// prefix in darwinKind.
var darwinNetworkTypes = map[string]bool{"smbfs": true, "nfs": true, "afpfs": true, "webdav": true, "ftp": true}

// darwinKind classifies a root on macOS from its statfs facts and the user's home directory. Network wins, then the
// two cloud locations, then external volumes.
func darwinKind(fs darwinFS, root, home string) repo.VolumeKind {
	name := strings.ToLower(fs.TypeName)
	switch {
	case fs.Flags&mntLocal == 0, darwinNetworkTypes[name], isFUSEName(name):
		return repo.VolumeNetwork
	case home != "" && hasPathPrefix(root, home+"/Library/Mobile Documents", '/'):
		return repo.VolumeICloudDrive
	case home != "" && hasPathPrefix(root, home+"/Library/CloudStorage", '/'):
		return repo.VolumeCloudFiles
	case fs.Flags&mntRootFS == 0 && hasPathPrefix(fs.MountOn, "/Volumes", '/') && fs.MountOn != "/Volumes":
		// A local volume mounted under /Volumes that is not the boot volume: an external or removable disk.
		return repo.VolumeExternal
	default:
		return repo.VolumeLocal
	}
}

func isFUSEName(lower string) bool {
	return strings.Contains(lower, "fuse") || strings.HasPrefix(lower, "osxfuse") || strings.HasPrefix(lower, "macfuse")
}

// Linux statfs f_type magic numbers of network and user-space file systems (linux/magic.h).
var linuxNetworkMagic = map[uint32]bool{
	0x6969:     true, // NFS_SUPER_MAGIC
	0x517B:     true, // SMB_SUPER_MAGIC
	0xFF534D42: true, // CIFS_MAGIC_NUMBER
	0xFE534D42: true, // SMB2_MAGIC_NUMBER
	0x65735546: true, // FUSE_SUPER_MAGIC (also virtiofs and sshfs)
	0x01021997: true, // V9FS_MAGIC (9p)
	0x00C36400: true, // CEPH_SUPER_MAGIC
	0x564C:     true, // NCP_SUPER_MAGIC
	0x73757245: true, // CODA_SUPER_MAGIC
	0x5346414F: true, // AFS_SUPER_MAGIC
	0x6B414653: true, // AFS_FS_MAGIC (kAFS)
	0x0BD00BD0: true, // LL_SUPER_MAGIC (Lustre)
	0x786F4256: true, // VBOXSF_SUPER_MAGIC
}

// linuxKind classifies a root on Linux from the f_type of its statfs.
func linuxKind(fsType uint32) repo.VolumeKind {
	if linuxNetworkMagic[fsType] {
		return repo.VolumeNetwork
	}
	return repo.VolumeLocal
}

// Windows GetDriveType results.
const (
	driveRemovable uint32 = 2
	driveRemote    uint32 = 4
)

// windowsKind classifies a root on Windows. driveType is GetDriveTypeW of the root's volume; cloudRoots are the sync
// roots of cloud-files providers (OneDrive and similar). A UNC path is always a network path.
func windowsKind(root string, driveType uint32, cloudRoots []string) repo.VolumeKind {
	switch {
	case isUNC(root), driveType == driveRemote:
		return repo.VolumeNetwork
	case isUnderAny(root, cloudRoots):
		return repo.VolumeCloudFiles
	case driveType == driveRemovable:
		return repo.VolumeExternal
	default:
		return repo.VolumeLocal
	}
}

func isUNC(p string) bool {
	return strings.HasPrefix(p, `\\`) && !strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\\?\UNC\`)
}

func isUnderAny(p string, roots []string) bool {
	for _, r := range roots {
		if r != "" && hasPathPrefix(p, r, '\\') {
			return true
		}
	}
	return false
}

// hasPathPrefix reports whether p is prefix or inside it, comparing whole path elements. Either separator counts, and
// case is ignored for Windows-style paths (sep '\\').
func hasPathPrefix(p, prefix string, sep byte) bool {
	norm := func(s string) string {
		s = strings.ReplaceAll(s, "\\", "/")
		s = strings.TrimRight(s, "/")
		if sep == '\\' {
			s = strings.ToLower(s)
		}
		return s
	}
	p, prefix = norm(p), norm(prefix)
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// File attribute bits.
const (
	// sfDataless is SF_DATALESS in st_flags (<sys/stat.h>): the content is not on this Mac. It covers iCloud Drive
	// and every File Provider.
	sfDataless uint32 = 0x40000000
	// attrOffline, attrRecallOnOpen and attrRecallOnDataAccess are the Windows file attributes of a placeholder
	// whose reading would download it.
	attrOffline            uint32 = 0x00001000
	attrRecallOnOpen       uint32 = 0x00040000
	attrRecallOnDataAccess uint32 = 0x00400000
)

// darwinDataless reports whether st_flags marks a dataless file.
func darwinDataless(flags uint32) bool { return flags&sfDataless != 0 }

// windowsPlaceholder reports whether file attributes mark a file that reading would recall.
func windowsPlaceholder(attrs uint32) bool {
	return attrs&(attrOffline|attrRecallOnOpen|attrRecallOnDataAccess) != 0
}

// mountPrefix returns the directory that is the mount point (or share root) a root would live under when it is on a
// removable or network volume, by the OS's conventions, or "" when root is not under such a location (then its
// volume is the boot volume, which is always mounted).
func mountPrefix(root string) string {
	if isUNC(root) {
		// \\server\share
		parts := strings.Split(strings.TrimLeft(root, `\`), `\`)
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return `\\` + parts[0] + `\` + parts[1]
		}
		return ""
	}
	if len(root) >= 3 && root[1] == ':' && (root[2] == '\\' || root[2] == '/') {
		return root[:2] + `\`
	}
	slashed := strings.TrimPrefix(root, "/")
	parts := strings.Split(slashed, "/")
	depth := 0
	switch {
	case len(parts) > 0 && (parts[0] == "Volumes" || parts[0] == "mnt"):
		depth = 2
	case len(parts) > 0 && parts[0] == "media", len(parts) > 1 && parts[0] == "run" && parts[1] == "media":
		// /media/<user>/<name> and /run/media/<user>/<name>
		depth = 3
		if parts[0] == "run" {
			depth = 4
		}
	default:
		return ""
	}
	if !strings.HasPrefix(root, "/") || len(parts) < depth || containsEmpty(parts[:depth]) {
		return ""
	}
	return "/" + strings.Join(parts[:depth], "/")
}

func containsEmpty(parts []string) bool {
	return slices.Contains(parts, "")
}

// availability is Availability with the existence check injected: a root whose mount point is gone is offline.
func availability(root string, exists func(string) bool) repo.Availability {
	mp := mountPrefix(root)
	if mp == "" || exists(mp) {
		return repo.Present
	}
	return repo.OfflineVolume
}
