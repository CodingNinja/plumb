package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path"
	"strconv"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// ExportFormat is the version of the fixture layout Export writes (decisions/m6a-03-export-format.md).
const ExportFormat = 1

// defaultEventTimeout bounds how long an event run waits for its events; requestTimeout bounds one response.
const (
	defaultEventTimeout = 10 * time.Minute
	requestTimeout      = time.Minute
)

// Call is one request an area declares for export.
type Call struct {
	Method string
	// Params is marshalled as the request's params (a gen params struct or a map); nil means {}.
	Params any
	// Name is the answer's file name without .json; empty means the first 12 hex digits of the SHA-256 of the
	// canonical params.
	Name string
}

// EventRun is one scripted subscription: subscribe to Topic with Params, send Calls (in order, after the
// subscribe result) and record the first Events sub.event payloads.
type EventRun struct {
	Name    string
	Topic   gen.Topic
	Params  gen.TopicParams
	Events  int
	Calls   []Call
	Timeout time.Duration // how long to wait for the events; 0 means 10 minutes
}

// ExportSpec is what an area exports.
type ExportSpec struct {
	Area   string
	Calls  []Call
	Events []EventRun
	// NewHost builds a fresh host: the calls share one, and every event run gets its own, so each starts at as_of.
	NewHost func() (*Host, error)
	// Session is the base session config (server, principal, account, authorizer).
	Session session.Config
}

// IndexEntry is one line of responses/<area>/index.json.
type IndexEntry struct {
	Method string         `json:"method"`
	Params jsontext.Value `json:"params"`
	// Outcome is "result" or "error": which member of the JSON-RPC response the file holds.
	Outcome string `json:"outcome"`
	File    string `json:"file"`
}

// Index is responses/<area>/index.json.
type Index struct {
	Format int          `json:"format"`
	Area   string       `json:"area"`
	Calls  []IndexEntry `json:"calls"`
}

// Export runs the spec against real sessions and returns the fixture files (slash path under fixtures-demo ->
// content). The output is deterministic when the run is: callers run it inside a testing/synctest bubble, so the
// demo clock starts at as_of and the timer fires at exact instants.
func Export(ctx context.Context, spec *ExportSpec) (map[string][]byte, error) {
	if spec.Area == "" || spec.NewHost == nil {
		return nil, errors.New("export: Area and NewHost are required")
	}
	files := map[string][]byte{}
	if len(spec.Calls) > 0 {
		if err := exportCalls(ctx, spec, files); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	for i := range spec.Events {
		run := &spec.Events[i]
		name := path.Join("events", spec.Area, string(run.Topic), run.Name+".jsonl")
		if run.Name == "" || seen[name] {
			return nil, fmt.Errorf("export: event run %d needs a unique name", i)
		}
		seen[name] = true
		data, err := exportEvents(ctx, spec, run)
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", name, err)
		}
		files[name] = data
	}
	return files, nil
}

func exportCalls(ctx context.Context, spec *ExportSpec, files map[string][]byte) error {
	c, stop, err := openClient(ctx, spec)
	if err != nil {
		return err
	}
	defer stop()
	index := Index{Format: ExportFormat, Area: spec.Area, Calls: []IndexEntry{}}
	keys := map[string]bool{}
	for i := range spec.Calls {
		call := &spec.Calls[i]
		params, err := marshalParams(call.Params)
		if err != nil {
			return fmt.Errorf("export %s: %w", call.Method, err)
		}
		canon, err := CanonicalParams(params)
		if err != nil {
			return fmt.Errorf("export %s: %w", call.Method, err)
		}
		k := call.Method + "\x00" + string(canon)
		if keys[k] {
			return fmt.Errorf("export: %s %s is declared twice", call.Method, canon)
		}
		keys[k] = true
		name := call.Name
		if name == "" {
			sum := sha256.Sum256(canon)
			name = hex.EncodeToString(sum[:6])
		}
		file := path.Join(call.Method, name+".json")
		resp, err := c.request(ctx, call.Method, params)
		if err != nil {
			return fmt.Errorf("export %s: %w", call.Method, err)
		}
		outcome, body := "result", resp.Result
		if len(resp.Error) > 0 {
			outcome, body = "error", resp.Error
		}
		full := path.Join("responses", spec.Area, file)
		if _, dup := files[full]; dup {
			return fmt.Errorf("export: two calls write %s", full)
		}
		files[full] = compactLine(body)
		index.Calls = append(index.Calls, IndexEntry{Method: call.Method, Params: canon, Outcome: outcome, File: file})
	}
	data, err := json.Marshal(&index, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	files[path.Join("responses", spec.Area, "index.json")] = append(data, '\n')
	return nil
}

func exportEvents(ctx context.Context, spec *ExportSpec, run *EventRun) ([]byte, error) {
	if run.Events < 0 {
		return nil, errors.New("negative event count")
	}
	c, stop, err := openClient(ctx, spec)
	if err != nil {
		return nil, err
	}
	defer stop()
	params, err := json.Marshal(&gen.SubscribeParams{Topic: run.Topic, Params: run.Params})
	if err != nil {
		return nil, err
	}
	resp, err := c.request(ctx, gen.MethodSubscribe, params)
	if err != nil {
		return nil, err
	}
	if len(resp.Error) > 0 {
		return nil, fmt.Errorf("subscribe failed: %s", resp.Error)
	}
	var sub struct {
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(resp.Result, &sub); err != nil {
		return nil, err
	}
	out := compactLine(resp.Result)
	for i := range run.Calls {
		p, err := marshalParams(run.Calls[i].Params)
		if err != nil {
			return nil, err
		}
		r, err := c.request(ctx, run.Calls[i].Method, p)
		if err != nil {
			return nil, err
		}
		if len(r.Error) > 0 {
			return nil, fmt.Errorf("%s failed: %s", run.Calls[i].Method, r.Error)
		}
	}
	timeout := run.Timeout
	if timeout <= 0 {
		timeout = defaultEventTimeout
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for got := 0; got < run.Events; {
		m, err := c.next(ctx, deadline.C)
		if err != nil {
			return nil, fmt.Errorf("after %d of %d events: %w", got, run.Events, err)
		}
		var p struct {
			Sub string `json:"sub"`
		}
		if m.Method == gen.MethodSubReset {
			return nil, fmt.Errorf("after %d of %d events: sub.reset %s", got, run.Events, m.Params)
		}
		if m.Method != gen.MethodSubEvent || json.Unmarshal(m.Params, &p) != nil || p.Sub != sub.Sub {
			continue
		}
		out = append(out, compactLine(m.Params)...)
		got++
	}
	return out, nil
}

func marshalParams(p any) (jsontext.Value, error) {
	if p == nil {
		return jsontext.Value("{}"), nil
	}
	data, err := json.Marshal(p, json.Deterministic(true))
	return jsontext.Value(data), err
}

func compactLine(v jsontext.Value) []byte {
	c := v.Clone()
	_ = c.Compact() // v came from the session's encoder: valid JSON
	return append(c, '\n')
}

// wireFrame is one frame from the session.
type wireFrame struct {
	ID     string         `json:"id,omitzero"`
	Method string         `json:"method,omitzero"`
	Params jsontext.Value `json:"params,omitzero"`
	Result jsontext.Value `json:"result,omitzero"`
	Error  jsontext.Value `json:"error,omitzero"`
}

// exportClient is the exporter's side of one session.
type exportClient struct {
	conn  *memConn
	n     int
	queue []wireFrame // frames read while waiting for a response
}

func openClient(ctx context.Context, spec *ExportSpec) (*exportClient, func(), error) {
	h, err := spec.NewHost()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	cfg := h.SessionConfig(&spec.Session)
	conn := newMemConn()
	done := make(chan struct{})
	go func() {
		defer close(done)
		session.Run(ctx, &cfg, conn)
	}()
	hostDone := make(chan struct{})
	go func() {
		defer close(hostDone)
		h.Run(ctx)
	}()
	stop := func() {
		cancel()
		<-done
		<-hostDone
	}
	c := &exportClient{conn: conn}
	hello, err := json.Marshal(&gen.SessionHelloParams{
		Client: gen.ClientInfo{Name: "plumb-demo-export", Version: "1", Platform: "go", Build: "export"},
		Auth:   gen.HelloAuth{Kind: spec.Session.AuthKind},
		Want:   gen.HelloWant{OpsVersion: gen.ProtocolVersion, Features: []string{Feature}},
		Capabilities: []gen.ClientCapability{
			gen.ClientCapabilityOpenInEditor, gen.ClientCapabilityRenderMermaid, gen.ClientCapabilityNativeNotifications,
		},
	})
	if err == nil {
		var r wireFrame
		r, err = c.request(ctx, gen.MethodSessionHello, hello)
		if err == nil && len(r.Error) > 0 {
			err = fmt.Errorf("session.hello failed: %s", r.Error)
		}
	}
	if err != nil {
		stop()
		return nil, nil, err
	}
	return c, stop, nil
}

// request sends one request and returns its response; notifications that arrive meanwhile are kept for next.
func (c *exportClient) request(ctx context.Context, method string, params jsontext.Value) (wireFrame, error) {
	c.n++
	id := "x" + strconv.Itoa(c.n)
	frame, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params},
		json.Deterministic(true))
	if err != nil {
		return wireFrame{}, err
	}
	if err := c.conn.send(ctx, frame); err != nil {
		return wireFrame{}, err
	}
	wait := time.NewTimer(requestTimeout)
	defer wait.Stop()
	for {
		m, err := c.read(ctx, wait.C)
		if err != nil {
			return wireFrame{}, err
		}
		if m.ID == id {
			return m, nil
		}
		c.queue = append(c.queue, m)
	}
}

// next returns the next notification, first from those queued during requests.
func (c *exportClient) next(ctx context.Context, timeout <-chan time.Time) (wireFrame, error) {
	if len(c.queue) > 0 {
		m := c.queue[0]
		c.queue = c.queue[1:]
		return m, nil
	}
	return c.read(ctx, timeout)
}

func (c *exportClient) read(ctx context.Context, timeout <-chan time.Time) (wireFrame, error) {
	select {
	case data := <-c.conn.out:
		var m wireFrame
		if err := json.Unmarshal(data, &m); err != nil {
			return wireFrame{}, err
		}
		return m, nil
	case <-c.conn.closed:
		return wireFrame{}, errConnClosed
	case <-timeout:
		return wireFrame{}, errors.New("timed out")
	case <-ctx.Done():
		return wireFrame{}, ctx.Err()
	}
}
