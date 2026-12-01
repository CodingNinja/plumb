package repo

import "plumb.app/backend/internal/core/ids"

// RepoID identifies a registered repository (= ledger.repositories.id). It is a UUIDv7 (S8).
type RepoID = ids.ID

// ObjectFormat is a repository's hash function, as stored in repositories.object_format.
type ObjectFormat string

// The object formats git supports.
const (
	SHA1   ObjectFormat = "sha1"
	SHA256 ObjectFormat = "sha256"
)

// Valid reports whether f is a known object format.
func (f ObjectFormat) Valid() bool { return f == SHA1 || f == SHA256 }

// VolumeKind classifies the volume a repository lives on (repositories.volume_kind, §10.1, AM1 §9).
type VolumeKind string

// The volume kinds. CloudFiles covers File Provider folders on macOS and OneDrive-style placeholder folders on
// Windows; ICloudDrive is the macOS iCloud Drive folder.
const (
	VolumeLocal       VolumeKind = "local"
	VolumeNetwork     VolumeKind = "network"
	VolumeExternal    VolumeKind = "external"
	VolumeICloudDrive VolumeKind = "icloud_drive"
	VolumeCloudFiles  VolumeKind = "cloud_files"
)

// Valid reports whether k is a known volume kind.
func (k VolumeKind) Valid() bool {
	switch k {
	case VolumeLocal, VolumeNetwork, VolumeExternal, VolumeICloudDrive, VolumeCloudFiles:
		return true
	default:
		return false
	}
}

// WatchMode is how changes in a repository are detected (repositories.watch_mode): one native backend per OS, or
// polling where native events are unreliable (network volumes).
type WatchMode string

// The watch modes.
const (
	WatchFSEvents WatchMode = "fsevents"
	WatchInotify  WatchMode = "inotify"
	WatchRDCW     WatchMode = "rdcw"
	WatchPolling  WatchMode = "polling"
)

// Valid reports whether m is a known watch mode.
func (m WatchMode) Valid() bool {
	switch m {
	case WatchFSEvents, WatchInotify, WatchRDCW, WatchPolling:
		return true
	default:
		return false
	}
}

// Availability says whether a file's content can be read without side effects (snapshot_files.availability,
// §10.17).
type Availability string

// The availability values. Dataless covers an APFS dataless file (iCloud Drive, File Provider) and a Windows
// recall-on-data-access placeholder (OneDrive); reading either would download it, so Plumb never does.
const (
	Present         Availability = "present"
	NotCheckedOut   Availability = "not_checked_out" // outside the sparse-checkout cone
	Dataless        Availability = "dataless"
	BlobUnavailable Availability = "blob_unavailable" // partial clone: the object was never fetched
	OfflineVolume   Availability = "offline_volume"   // the volume is unmounted; never treated as deleted
)

// Valid reports whether a is a known availability.
func (a Availability) Valid() bool {
	switch a {
	case Present, NotCheckedOut, Dataless, BlobUnavailable, OfflineVolume:
		return true
	default:
		return false
	}
}

// LocatorKind says what a Locator's Data holds.
type LocatorKind string

// The locator kinds: a macOS bookmark (plain, or security-scoped for a sandboxed app), a file id (Linux and
// Windows: volume plus file id, so a moved folder can be found again), or nothing beyond the stored path.
const (
	LocatorBookmark       LocatorKind = "bookmark"
	LocatorBookmarkScoped LocatorKind = "bookmark_scoped"
	LocatorFileID         LocatorKind = "file_id"
	LocatorPathOnly       LocatorKind = "path_only"
)

// Valid reports whether k is a known locator kind.
func (k LocatorKind) Valid() bool {
	switch k {
	case LocatorBookmark, LocatorBookmarkScoped, LocatorFileID, LocatorPathOnly:
		return true
	default:
		return false
	}
}

// Locator finds a registered repository again after it moves: the platform part stored next to its path. Data is
// opaque outside the platform's resolver and empty for LocatorPathOnly.
type Locator struct {
	Kind LocatorKind
	Data []byte
}
