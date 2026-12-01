package daemon

import (
	"plumb.app/backend/internal/service/sessionreview"
	recactivity "plumb.app/backend/internal/store/records/activity"
)

var _ sessionreview.Host = (*Daemon)(nil)

// TranscriptLog implements sessionreview.Host: Session review keeps imported transcripts in activity.sqlite. Nil
// when the activity database is not open for writing.
func (d *Daemon) TranscriptLog() *recactivity.Log {
	if d.files == nil || d.files.Activity() == nil {
		return nil
	}
	l, err := recactivity.New(d.files.Activity(), d.clk)
	if err != nil {
		return nil
	}
	return l
}
