package conformance

// The demo transcript runner: the m0b-06 runner with a demo host behind the session (plumbd -mode demo). A demo
// transcript lives in testdata/demo_<area>_transcripts/*.jsonl (a directory, so the standalone TestTranscripts
// never picks it up) and uses the same steps, plus an optional first line that configures the host:
//
//	{"demo": {"events_ms": 2000, "latency_ms": 0, "fail": "method=plumb_code,…", "clock": "RFC 3339"}}
//
// events_ms 0 (the default) turns the demo timer off; clock defaults to the world's as_of. The world is the
// committed fixtures-demo. The session runs over net.Pipe inside a synctest bubble, so the demo clock reads as_of
// at the first step and advances exactly with the bubble's fake time: an event at at_ms 2000 carries as_of + 2 s.
//
// An area's transcripts run with runDemoTranscripts(t, "demo_<area>_transcripts", areas), where areas builds fresh
// areas for each transcript.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
)

// demoOpen is the optional first line of a demo transcript.
type demoOpen struct {
	EventsMS  int64  `json:"events_ms"`
	LatencyMS int64  `json:"latency_ms"`
	Fail      string `json:"fail"`
	Clock     string `json:"clock"`
}

// runDemoTranscripts replays every testdata/<dir>/*.jsonl against a demo host built from areas().
func runDemoTranscripts(t *testing.T, dir string, areas func() []host.Area) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no transcripts in testdata/%s", dir)
	}
	w := hosttest.World(t)
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".jsonl"), func(t *testing.T) {
			demo, steps := loadDemo(t, file)
			cfg := host.Config{
				World:   w,
				Events:  time.Duration(demo.EventsMS) * time.Millisecond,
				Latency: time.Duration(demo.LatencyMS) * time.Millisecond,
			}
			if demo.Clock != "" {
				start, err := time.Parse(time.RFC3339, demo.Clock)
				if err != nil {
					t.Fatalf("demo.clock: %v", err)
				}
				cfg.Start = start
			}
			fail, err := host.ParseFail(demo.Fail)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Fail = fail
			synctest.Test(t, func(t *testing.T) { replayDemo(t, &cfg, areas(), steps) })
		})
	}
}

// loadDemo reads a demo transcript: the optional demo line, then the steps as load reads them.
func loadDemo(t *testing.T, file string) (demoOpen, []step) {
	t.Helper()
	data, err := os.ReadFile(file) //nolint:gosec // G304: a transcript under testdata, from filepath.Glob
	if err != nil {
		t.Fatal(err)
	}
	var demo demoOpen
	var steps []step
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 4<<20)
	first := true
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if first {
			first = false
			var d struct {
				Demo *demoOpen `json:"demo"`
				Note string    `json:"note"`
			}
			if json.Unmarshal(line, &d, json.RejectUnknownMembers(true)) == nil && d.Demo != nil {
				demo = *d.Demo
				continue
			}
		}
		var s step
		if err := json.Unmarshal(line, &s, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("%s:%d: %v", file, n, err)
		}
		if s.Open != nil && len(steps) > 0 {
			t.Fatalf("%s:%d: open must be the first step", file, n)
		}
		if s.Note != "" && isNoteOnly(&s) {
			continue
		}
		steps = append(steps, s)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return demo, steps
}

func replayDemo(t *testing.T, cfg *host.Config, areas []host.Area, steps []step) {
	open := openStep{Subprotocols: nil, Peer: "ok"}
	if len(steps) > 0 && steps[0].Open != nil {
		open = *steps[0].Open
		steps = steps[1:]
	}
	if open.Subprotocols == nil {
		open.Subprotocols = []string{gen.Subprotocol}
	}
	start := time.Now()
	h, err := host.New(cfg, areas...)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stopHost := context.WithCancel(context.Background())
	hostDone := make(chan struct{})
	go func() {
		defer close(hostDone)
		h.Run(ctx)
	}()
	base := hosttest.Session()
	base.SendQueueEvents = open.SendQueueEvents
	base.MaxSubscriptions = open.MaxSubscriptions
	srv := server.New(&server.Config{
		PeerCheck: func(net.Conn) error { return nil },
		Session:   h.SessionConfig(&base),
	})
	l := newPipeListener()
	go func() { _ = srv.Serve(l) }()
	cl := dial(t, l, open.Subprotocols)
	t.Cleanup(func() {
		cl.resume()
		_ = cl.c.CloseNow()
		_ = srv.Shutdown(context.Background())
		_ = l.Close()
		stopHost()
		<-hostDone
		synctest.Wait()
	})
	runSteps(t, srv, cl, steps, start)
}

// runSteps is replay's step loop for a server the caller started.
func runSteps(t *testing.T, srv *server.Server, cl *client, steps []step, start time.Time) {
	paused := false
	for i := range steps {
		s := &steps[i]
		where := fmt.Sprintf("step %d (%s)", i+1, describe(s))
		switch {
		case s.Send != nil:
			v := s.Send.Clone()
			if err := v.Compact(); err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			cl.write(t, where, websocket.MessageText, v)
		case s.SendRaw != nil:
			cl.write(t, where, websocket.MessageText, []byte(*s.SendRaw))
		case s.Recv != nil:
			r := cl.next(t, where)
			if r.err != nil {
				t.Fatalf("%s: connection ended: %v (close %d)", where, r.err, websocket.CloseStatus(r.err))
			}
			assertJSON(t, where, s.Recv, r.data)
			assertAt(t, where, s.AtMS, start)
		case s.Close != nil:
			r := cl.next(t, where)
			if r.err == nil {
				t.Fatalf("%s: got frame %s, want the connection to end", where, r.data)
			}
			want := websocket.StatusCode(*s.Close)
			if *s.Close == 0 {
				want = -1
			}
			if got := websocket.CloseStatus(r.err); got != want {
				t.Fatalf("%s: connection ended with %v (close %d), want close %d", where, r.err, got, want)
			}
			assertAt(t, where, s.AtMS, start)
		case s.SilenceMS > 0:
			time.Sleep(time.Duration(s.SilenceMS) * time.Millisecond)
			synctest.Wait()
			select {
			case r := <-cl.frames:
				t.Fatalf("%s: got %s (err %v), want silence", where, r.data, r.err)
			default:
			}
		case s.SleepMS > 0:
			time.Sleep(time.Duration(s.SleepMS) * time.Millisecond)
			synctest.Wait()
		case s.PauseReading:
			cl.pause()
			paused = true
		case s.ResumeReading:
			cl.resume()
			paused = false
		case s.Shutdown:
			if err := srv.Shutdown(t.Context()); err != nil {
				t.Fatalf("%s: shutdown: %v", where, err)
			}
		default:
			t.Fatalf("%s: step not supported in demo transcripts", where)
		}
	}
	if !paused {
		synctest.Wait()
		select {
		case r := <-cl.frames:
			if r.err == nil {
				t.Fatalf("after the last step: unexpected frame %s", r.data)
			}
		default:
		}
	}
}
