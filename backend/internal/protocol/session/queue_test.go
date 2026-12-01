package session

import (
	"context"
	"testing"
)

func popAll(t *testing.T, q *sendQueue) []string {
	t.Helper()
	q.close()
	var out []string
	for {
		data, ok := q.pop(context.Background())
		if !ok {
			return out
		}
		out = append(out, string(data))
	}
}

func TestSendQueueBoundsEventsByCountAndBytes(t *testing.T) {
	q := newSendQueue(2, 1<<20)
	if !q.pushEvent("a", []byte("1")) || !q.pushEvent("b", []byte("2")) {
		t.Fatal("events within the bound were refused")
	}
	if q.pushEvent("a", []byte("3")) {
		t.Fatal("a third event fit a queue of 2")
	}
	if !q.push([]byte("response")) {
		t.Fatal("a response was refused: responses never count against the event bound")
	}
	q = newSendQueue(100, 10)
	if !q.pushEvent("a", []byte("12345")) || q.pushEvent("a", []byte("123456")) {
		t.Fatal("the byte bound was not applied")
	}
}

func TestSendQueueDropSubKeepsOrderAndFreesRoom(t *testing.T) {
	q := newSendQueue(3, 1<<20)
	q.pushEvent("a", []byte("a1"))
	q.push([]byte("r1"))
	q.pushEvent("b", []byte("b1"))
	q.pushEvent("a", []byte("a2"))
	q.dropSub("a", []byte("reset-a"))
	if !q.pushEvent("b", []byte("b2")) || !q.pushEvent("b", []byte("b3")) {
		t.Fatal("dropping a's events freed no room")
	}
	got := popAll(t, q)
	want := []string{"r1", "b1", "reset-a", "b2", "b3"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if q.events != 0 || q.bytes != 0 {
		t.Errorf("accounting left %d events, %d bytes", q.events, q.bytes)
	}
}

func TestSendQueueClosedRefusesAndPopEndsOnContext(t *testing.T) {
	q := newSendQueue(3, 100)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := q.pop(ctx); ok {
		t.Fatal("pop on an empty queue with a done context returned a frame")
	}
	q.close()
	if q.push([]byte("x")) || q.pushEvent("a", []byte("x")) {
		t.Fatal("a closing queue took a frame")
	}
}
