package volumes

import (
	"testing"

	"plumb.app/backend/internal/core/repo"
)

func TestDarwinKind(t *testing.T) {
	const home = "/Users/ann"
	tests := []struct {
		name string
		fs   darwinFS
		root string
		want repo.VolumeKind
	}{
		{"internal apfs", darwinFS{"apfs", mntLocal | mntRootFS, "/"}, home + "/code/app", repo.VolumeLocal},
		{"data volume", darwinFS{"apfs", mntLocal, "/System/Volumes/Data"}, home + "/code", repo.VolumeLocal},
		{"smb", darwinFS{"smbfs", 0, "/Volumes/share"}, "/Volumes/share/app", repo.VolumeNetwork},
		{"nfs", darwinFS{"nfs", 0, "/Volumes/nas"}, "/Volumes/nas/app", repo.VolumeNetwork},
		{"afp", darwinFS{"afpfs", 0, "/Volumes/old"}, "/Volumes/old/app", repo.VolumeNetwork},
		{"webdav", darwinFS{"webdav", 0, "/Volumes/dav"}, "/Volumes/dav/app", repo.VolumeNetwork},
		{"macfuse sshfs", darwinFS{"macfuse", mntLocal, "/Volumes/ssh"}, "/Volumes/ssh/app", repo.VolumeNetwork},
		{"local flag unset only", darwinFS{"apfs", 0, "/Volumes/x"}, "/Volumes/x", repo.VolumeNetwork},
		{"external apfs", darwinFS{"apfs", mntLocal, "/Volumes/Backup"}, "/Volumes/Backup/app", repo.VolumeExternal},
		{"external exfat", darwinFS{"exfat", mntLocal, "/Volumes/USB"}, "/Volumes/USB/app", repo.VolumeExternal},
		{"icloud drive", darwinFS{"apfs", mntLocal, "/System/Volumes/Data"}, home + "/Library/Mobile Documents/com~apple~CloudDocs/app", repo.VolumeICloudDrive},
		{"cloud storage", darwinFS{"apfs", mntLocal, "/System/Volumes/Data"}, home + "/Library/CloudStorage/Dropbox/app", repo.VolumeCloudFiles},
		{"lookalike dir", darwinFS{"apfs", mntLocal, "/System/Volumes/Data"}, home + "/Library/CloudStorageX/app", repo.VolumeLocal},
		{"/Volumes itself", darwinFS{"apfs", mntLocal, "/Volumes"}, "/Volumes", repo.VolumeLocal},
	}
	for _, tt := range tests {
		if got := darwinKind(tt.fs, tt.root, home); got != tt.want {
			t.Errorf("%s: darwinKind = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestLinuxKind(t *testing.T) {
	tests := []struct {
		name  string
		magic uint32
		want  repo.VolumeKind
	}{
		{"ext4", 0xEF53, repo.VolumeLocal},
		{"btrfs", 0x9123683E, repo.VolumeLocal},
		{"xfs", 0x58465342, repo.VolumeLocal},
		{"tmpfs", 0x01021994, repo.VolumeLocal},
		{"nfs", 0x6969, repo.VolumeNetwork},
		{"smb", 0x517B, repo.VolumeNetwork},
		{"cifs", 0xFF534D42, repo.VolumeNetwork},
		{"smb2", 0xFE534D42, repo.VolumeNetwork},
		{"fuse", 0x65735546, repo.VolumeNetwork},
		{"9p", 0x01021997, repo.VolumeNetwork},
		{"ceph", 0x00C36400, repo.VolumeNetwork},
	}
	for _, tt := range tests {
		if got := linuxKind(tt.magic); got != tt.want {
			t.Errorf("%s: linuxKind(%#x) = %q, want %q", tt.name, tt.magic, got, tt.want)
		}
	}
}

func TestWindowsKind(t *testing.T) {
	cloud := []string{`C:\Users\ann\OneDrive`, `C:\Users\ann\OneDrive - Contoso`}
	tests := []struct {
		name  string
		root  string
		drive uint32
		want  repo.VolumeKind
	}{
		{"fixed drive", `C:\code\app`, 3, repo.VolumeLocal},
		{"mapped drive", `Z:\app`, driveRemote, repo.VolumeNetwork},
		{"unc", `\\nas\share\app`, 3, repo.VolumeNetwork},
		{"extended unc", `\\?\UNC\nas\share\app`, 3, repo.VolumeNetwork},
		{"usb", `E:\app`, driveRemovable, repo.VolumeExternal},
		{"onedrive", `C:\Users\ann\OneDrive\app`, 3, repo.VolumeCloudFiles},
		{"onedrive business, other case", `c:\users\ann\onedrive - contoso\app`, 3, repo.VolumeCloudFiles},
		{"onedrive root itself", `C:\Users\ann\OneDrive`, 3, repo.VolumeCloudFiles},
		{"lookalike", `C:\Users\ann\OneDriveX\app`, 3, repo.VolumeLocal},
		{"extended local", `\\?\C:\code`, 3, repo.VolumeLocal},
	}
	for _, tt := range tests {
		if got := windowsKind(tt.root, tt.drive, cloud); got != tt.want {
			t.Errorf("%s: windowsKind = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestPlaceholderBits(t *testing.T) {
	if darwinDataless(0) || darwinDataless(0x00000002) || !darwinDataless(sfDataless) || !darwinDataless(sfDataless|0x20) {
		t.Error("darwinDataless wrong")
	}
	const (
		archive      = 0x20
		reparsePoint = 0x400
	)
	for _, tt := range []struct {
		attrs uint32
		want  bool
	}{
		{0, false},
		{archive, false},
		{archive | reparsePoint, false},
		{0x00400000 | archive, true}, // RECALL_ON_DATA_ACCESS: OneDrive "online only"
		{0x00040000, true},           // RECALL_ON_OPEN
		{0x00001000, true},           // OFFLINE
	} {
		if got := windowsPlaceholder(tt.attrs); got != tt.want {
			t.Errorf("windowsPlaceholder(%#x) = %v, want %v", tt.attrs, got, tt.want)
		}
	}
}

func TestMountPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"/Volumes/Backup/code/app": "/Volumes/Backup",
		"/Volumes/Backup":          "/Volumes/Backup",
		"/Volumes":                 "",
		"/Users/ann/code":          "",
		"/media/ann/USB/app":       "/media/ann/USB",
		"/run/media/ann/USB/app/x": "/run/media/ann/USB",
		"/mnt/data/app":            "/mnt/data",
		"/media/ann":               "",
		`E:\app`:                   `E:\`,
		`e:/app`:                   `e:\`,
		`\\nas\share\app\x`:        `\\nas\share`,
		`\\nas`:                    "",
		"relative/Volumes/x":       "",
		"":                         "",
	} {
		if got := mountPrefix(in); got != want {
			t.Errorf("mountPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAvailabilityMapping(t *testing.T) {
	mounted := map[string]bool{"/Volumes/Backup": true}
	exists := func(p string) bool { return mounted[p] }
	for root, want := range map[string]repo.Availability{
		"/Volumes/Backup/app": repo.Present,
		"/Volumes/Gone/app":   repo.OfflineVolume,
		"/Users/ann/app":      repo.Present, // boot volume: always mounted
		`Q:\app`:              repo.OfflineVolume,
		`\\nas\share\app`:     repo.OfflineVolume,
	} {
		if got := availability(root, exists); got != want {
			t.Errorf("availability(%q) = %q, want %q", root, got, want)
		}
	}
}
