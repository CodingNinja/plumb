// Command writeprobe times user writes through the real protocol while plumbd indexes (task b2-04): it connects to
// plumbd's socket as a local client, and once a second it times system.ping (no write, the dispatcher baseline), a
// documents.annotate (a judgment written to the ledger) and, once findings exist, a findings.setState round trip.
// Every sample is one CSV line: unix_ms,op,ms,error. It stops at -duration or on SIGINT/SIGTERM.
//
//	go run ./tests/writeprobe -socket <data>/run/plumb.sock -out samples.csv -duration 10m
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"

	"plumb.app/backend/internal/protocol/gen"
)

var (
	annotateEvery = 1
	readOnly      bool
)

func main() {
	socket := flag.String("socket", "", "plumbd's Unix socket")
	out := flag.String("out", "writeprobe.csv", "CSV of samples")
	duration := flag.Duration("duration", 10*time.Minute, "how long to probe")
	every := flag.Duration("every", time.Second, "time between rounds")
	idleFor := flag.Duration("idle", 2*time.Minute, "stop after the repository has been ready this long (0: never)")
	flag.IntVar(&annotateEvery, "annotate-every", 1, "annotate every Nth round only (each annotate queues an L2 refresh)")
	flag.BoolVar(&readOnly, "read-only", false, "write nothing: record only pings, state changes and the first finding")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ctx, cancel := context.WithTimeout(ctx, *duration)
	err := run(ctx, *socket, *out, *every, *idleFor)
	cancel()
	stop()
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		_, _ = fmt.Fprintln(os.Stderr, "writeprobe:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, socket, out string, every, idleFor time.Duration) (err error) {
	f, err := os.Create(out) //nolint:gosec // the caller names the output file
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(f, format+"\n", args...) }
	line("unix_ms,op,ms,error")
	c, err := dial(ctx, socket)
	if err != nil {
		return err
	}
	defer func() { _ = c.ws.CloseNow() }()
	record := func(op string, start time.Time, err error) {
		msg := ""
		if err != nil {
			msg = strconv.Quote(err.Error())
		}
		line("%d,%s,%.1f,%s", start.UnixMilli(), op, float64(time.Since(start).Microseconds())/1000, msg)
	}
	var repoID, docUID, findingID, state string
	var readySince time.Time
	lifecycle := []gen.Lifecycle{gen.LifecycleActive, gen.LifecycleDraft}
	states := []gen.FindingJudgment{gen.FindingJudgmentConfirmed, gen.FindingJudgmentSuspected}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		start := time.Now()
		_, err := c.call(ctx, gen.MethodSystemPing, map[string]any{"nonce": "p"})
		record("ping", start, err)
		var r gen.ReposListResult
		if raw, err := c.call(ctx, gen.MethodReposList, map[string]any{}); err == nil && json.Unmarshal(raw, &r) == nil && len(r.Repos) > 0 {
			repoID = r.Repos[0].RepoID
			if s := string(r.Repos[0].State); s != state { // a state change, as a zero-length sample
				state = s
				line("%d,state_%s,0,", time.Now().UnixMilli(), s)
				readySince = time.Time{}
				if s == string(gen.RepoStateReady) {
					readySince = time.Now()
				}
			}
		}
		if repoID == "" {
			continue
		}
		if idleFor > 0 && !readySince.IsZero() && time.Since(readySince) >= idleFor {
			return nil
		}
		scope := map[string]any{"repo_id": repoID, "kind": "default"}
		if docUID == "" {
			var r gen.DocumentsListResult
			if raw, err := c.call(ctx, gen.MethodDocumentsList, map[string]any{"scope": scope, "limit": 5}); err == nil && json.Unmarshal(raw, &r) == nil && len(r.Items) > 0 {
				docUID = r.Items[0].DocUID
				record("pick_document", start, nil)
			}
		}
		if docUID != "" && !readOnly && n%annotateEvery == 0 {
			start = time.Now()
			_, err := c.call(ctx, gen.MethodDocumentsAnnotate, map[string]any{
				"doc_uid": docUID, "action": "mark_lifecycle", "lifecycle": lifecycle[n%2],
				"_meta": map[string]any{"repo_id": repoID, "idempotency_key": fmt.Sprintf("wp-a-%d-%d", start.UnixNano(), n)},
			})
			record("annotate", start, err)
			if err != nil {
				docUID = "" // a provisional document is replaced by the real one: list again
			}
		}
		if findingID == "" && n%3 == 0 {
			var r gen.FindingsListResult
			if raw, err := c.call(ctx, gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 1}); err == nil && json.Unmarshal(raw, &r) == nil && len(r.Findings) > 0 {
				findingID = r.Findings[0].FindingID
				record("first_finding", start, nil)
			}
		}
		if findingID != "" && !readOnly {
			start = time.Now()
			_, err := c.call(ctx, gen.MethodFindingsSetState, map[string]any{
				"finding_ids": []string{findingID}, "state": states[n%2], "extent": "item",
				"_meta": map[string]any{"repo_id": repoID, "idempotency_key": fmt.Sprintf("wp-s-%d-%d", start.UnixNano(), n)},
			})
			record("setstate", start, err)
		}
	}
}

type client struct {
	ws      *websocket.Conn
	mu      sync.Mutex
	next    int
	pending map[string]chan frame
}

type frame struct {
	ID     string         `json:"id"`
	Result jsontext.Value `json:"result"`
	Error  *gen.RPCError  `json:"error"`
}

func dial(ctx context.Context, socket string) (*client, error) {
	hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}}
	var ws *websocket.Conn
	for {
		var err error
		var resp *http.Response
		ws, resp, err = websocket.Dial(ctx, "ws://plumbd"+gen.Path, &websocket.DialOptions{
			HTTPClient: hc, Subprotocols: []string{gen.Subprotocol}, CompressionMode: websocket.CompressionDisabled,
		})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			break
		}
		select { // plumbd may not have opened its socket yet
		case <-ctx.Done():
			return nil, err
		case <-time.After(100 * time.Millisecond):
		}
	}
	ws.SetReadLimit(gen.MaxTextFrameBytes + 1024)
	c := &client{ws: ws, pending: map[string]chan frame{}}
	go c.read(context.WithoutCancel(ctx))
	_, err := c.call(ctx, gen.MethodSessionHello, map[string]any{
		"client":       map[string]string{"name": "plumb-writeprobe", "version": "0", "platform": "macos", "build": "0"},
		"auth":         map[string]string{"kind": "peer"},
		"want":         map[string]any{"ops_version": gen.ProtocolVersion, "features": []string{}},
		"capabilities": []string{},
	})
	return c, err
}

func (c *client) read(ctx context.Context) {
	for {
		_, data, err := c.ws.Read(ctx)
		if err != nil {
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil || f.ID == "" {
			continue // a notification
		}
		c.mu.Lock()
		ch := c.pending[f.ID]
		delete(c.pending, f.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
}

func (c *client) call(ctx context.Context, method string, params any) (jsontext.Value, error) {
	c.mu.Lock()
	c.next++
	id := strconv.Itoa(c.next)
	ch := make(chan frame, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if err := c.ws.Write(ctx, websocket.MessageText, req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case f := <-ch:
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
