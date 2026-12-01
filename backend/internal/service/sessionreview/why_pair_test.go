package sessionreview

import (
	"testing"

	"plumb.app/backend/internal/store/records/activity"
	"plumb.app/backend/internal/transcripts"
)

func TestWhyResultTextsPairByToolUseID(t *testing.T) {
	evs := []activity.TranscriptEvent{
		{Idx: 1, Type: transcripts.TypeToolCall, ToolUseID: "a"}, // never answered (interrupted)
		{Idx: 2, Type: transcripts.TypeToolCall, ToolUseID: "b"}, // the Read
		{Idx: 3, Type: transcripts.TypeToolResult, ToolUseID: "b", Text: "read text"},
	}
	got := resultTexts(evs)
	if got[2] != "read text" {
		t.Fatalf("Read got %q, want its own result", got[2])
	}
	if _, ok := got[1]; ok {
		t.Fatalf("the unanswered call got a result: %q", got[1])
	}
	// Results out of order still reach their own calls.
	evs = []activity.TranscriptEvent{
		{Idx: 1, Type: transcripts.TypeToolCall, ToolUseID: "a"},
		{Idx: 2, Type: transcripts.TypeToolCall, ToolUseID: "b"},
		{Idx: 3, Type: transcripts.TypeToolResult, ToolUseID: "b", Text: "B"},
		{Idx: 4, Type: transcripts.TypeToolResult, ToolUseID: "a", Text: "A"},
	}
	if got = resultTexts(evs); got[1] != "A" || got[2] != "B" {
		t.Fatalf("out of order: %v", got)
	}
	// Events stored before ids were kept pair in order.
	evs = []activity.TranscriptEvent{
		{Idx: 1, Type: transcripts.TypeToolCall}, {Idx: 2, Type: transcripts.TypeToolResult, Text: "x"},
	}
	if got = resultTexts(evs); got[1] != "x" {
		t.Fatalf("legacy: %v", got)
	}
}
