package watch

import "strings"

// Flags describe one event. The low bits have the same values as the FSEvents kFSEventStreamEventFlag* constants
// (fsevents_darwin.go checks this at compile time); the other backends translate into the same vocabulary.
type Flags uint32

// Stream-level flags: the consumer must reconcile instead of trusting the event list.
const (
	// MustScanSubDirs: events under Path were coalesced or lost; reconcile the subtree.
	MustScanSubDirs Flags = 0x00000001
	// UserDropped: events were dropped in user space (our buffer or the FSEvents client queue).
	UserDropped Flags = 0x00000002
	// KernelDropped: the kernel dropped events (FSEvents, an inotify queue overflow or an RDCW buffer overflow).
	KernelDropped Flags = 0x00000004
	// EventIDsWrapped: the FSEvents id counter wrapped; stored ids are useless.
	EventIDsWrapped Flags = 0x00000008
	// HistoryDone: the sinceWhen replay is complete; later events are live.
	HistoryDone Flags = 0x00000010
	// RootChanged: a watched root was moved, deleted or replaced.
	RootChanged Flags = 0x00000020
	// Mount: a volume was mounted under a watched root.
	Mount Flags = 0x00000040
	// Unmount: a volume was unmounted under a watched root.
	Unmount Flags = 0x00000080
)

// Item flags: what happened to the item at Path.
const (
	ItemCreated       Flags = 0x00000100
	ItemRemoved       Flags = 0x00000200
	ItemInodeMetaMod  Flags = 0x00000400
	ItemRenamed       Flags = 0x00000800
	ItemModified      Flags = 0x00001000
	ItemFinderInfoMod Flags = 0x00002000
	ItemChangeOwner   Flags = 0x00004000
	ItemXattrMod      Flags = 0x00008000
	ItemIsFile        Flags = 0x00010000
	ItemIsDir         Flags = 0x00020000
	ItemIsSymlink     Flags = 0x00040000
	OwnEvent          Flags = 0x00080000
	ItemIsHardlink    Flags = 0x00100000
	ItemIsLastHardlnk Flags = 0x00200000
	ItemCloned        Flags = 0x00400000
)

// ReplayUnavailable is Plumb's own flag (outside the FSEvents range): a replay was asked for but cannot be given
// (no replay on this OS, a different volume UUID, or no stored id). It arrives once per root, together with
// MustScanSubDirs, as the first event of the stream; the consumer runs a fast reconcile (APP_DESIGN §10.1).
const ReplayUnavailable Flags = 0x80000000

// NeedsReconcile is the set of flags after which the consumer must reconcile rather than trust the events.
const NeedsReconcile = MustScanSubDirs | UserDropped | KernelDropped | EventIDsWrapped | RootChanged |
	ReplayUnavailable

// knownFlags masks out bits we do not define (FSEvents may add new ones).
const knownFlags = 0x007fffff | ReplayUnavailable

var flagNames = [...]struct {
	f    Flags
	name string
}{
	{MustScanSubDirs, "MustScanSubDirs"},
	{UserDropped, "UserDropped"},
	{KernelDropped, "KernelDropped"},
	{EventIDsWrapped, "EventIDsWrapped"},
	{HistoryDone, "HistoryDone"},
	{RootChanged, "RootChanged"},
	{Mount, "Mount"},
	{Unmount, "Unmount"},
	{ItemCreated, "Created"},
	{ItemRemoved, "Removed"},
	{ItemInodeMetaMod, "InodeMetaMod"},
	{ItemRenamed, "Renamed"},
	{ItemModified, "Modified"},
	{ItemFinderInfoMod, "FinderInfoMod"},
	{ItemChangeOwner, "ChangeOwner"},
	{ItemXattrMod, "XattrMod"},
	{ItemIsFile, "IsFile"},
	{ItemIsDir, "IsDir"},
	{ItemIsSymlink, "IsSymlink"},
	{OwnEvent, "OwnEvent"},
	{ItemIsHardlink, "IsHardlink"},
	{ItemIsLastHardlnk, "IsLastHardlink"},
	{ItemCloned, "Cloned"},
	{ReplayUnavailable, "ReplayUnavailable"},
}

// Has reports whether every bit of g is set in f.
func (f Flags) Has(g Flags) bool { return f&g == g }

// Any reports whether at least one bit of g is set in f.
func (f Flags) Any(g Flags) bool { return f&g != 0 }

// String lists the set flags joined by "|", for logs and test failures.
func (f Flags) String() string {
	if f == 0 {
		return "0"
	}
	var b strings.Builder
	for _, n := range &flagNames {
		if f&n.f != 0 {
			if b.Len() > 0 {
				b.WriteByte('|')
			}
			b.WriteString(n.name)
		}
	}
	if b.Len() == 0 {
		return "0"
	}
	return b.String()
}
