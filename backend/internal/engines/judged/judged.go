package judged

import "slices"

// The lifecycle values of lifecycle_judged (and of a doc_overrides lifecycle).
const (
	Active     = "active"
	Completed  = "completed"
	Superseded = "superseded"
	Archived   = "archived"
	Historical = "historical"
)

// The lifecycle_final values that are not judged lifecycles.
const (
	NeedsReview = "needs_review"
	Draft       = "draft"
)

var judgedValues = []string{Active, Completed, Superseded, Archived, Historical}

// Override is the part of one human doc_overrides row that sets a lifecycle: Lifecycle, or SupersededBy (the uid of
// the superseding document) when the person marked the document superseded. At is the row's time in Unix ms.
type Override struct {
	Lifecycle    string
	SupersededBy string
	At           int64
}

// sets reports whether o changes the lifecycle at all.
func (o *Override) sets() bool {
	return slices.Contains(judgedValues, o.Lifecycle) || (o.Lifecycle == "" && o.SupersededBy != "")
}

// Judge returns lifecycle_judged: the newest override's lifecycle (superseded for a supersession), else base.
// overridden says whether an override decided. Of overrides with the same time the first wins. An override whose
// lifecycle is not a judged lifecycle changes nothing. A base outside the judged lifecycles reads as active.
func Judge(base string, overrides []Override) (value string, overridden bool) {
	var best *Override
	for i := range overrides {
		o := &overrides[i]
		if !o.sets() {
			continue
		}
		if best == nil || o.At > best.At {
			best = o
		}
	}
	switch {
	case best == nil:
		if slices.Contains(judgedValues, base) {
			return base, false
		}
		return Active, false
	case best.Lifecycle != "":
		return best.Lifecycle, true
	default:
		return Superseded, true
	}
}
