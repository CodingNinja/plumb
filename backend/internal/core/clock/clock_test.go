package clock

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSystemIsUTC(t *testing.T) {
	if loc := (System{}).Now().Location(); loc != time.UTC {
		t.Fatalf("System.Now location = %v, want UTC", loc)
	}
}

func TestSystemFollowsSynctestTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c Clock = System{}
		start := c.Now()
		time.Sleep(90 * time.Second)
		if got := c.Now().Sub(start); got != 90*time.Second {
			t.Fatalf("elapsed = %v, want 90s", got)
		}
	})
}

func TestFixed(t *testing.T) {
	at := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	var c Clock = Fixed(at)
	if !c.Now().Equal(at) {
		t.Fatalf("Fixed.Now = %v, want %v", c.Now(), at)
	}
}
