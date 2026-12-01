package derive

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"

	"plumb.app/backend/internal/engines/decay"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// monitoring supplies the freshness explanation's monitoring sentence (§10.6: "Updated after 8 of 10 past changes
// to Engine Trim; 3 changes since.", basis inferred) from the cochange_stats rows the decay engine wrote. It is
// loaded once per run; a document with no reported scope (n >= 5 and lift >= 1.5) has none.
type monitoring struct {
	views  *recindex.Views
	titles map[string]string // subsystem key -> title
}

func newMonitoring(ctx context.Context, env *Env) (*monitoring, error) {
	if env.IndexDB == nil {
		return &monitoring{}, nil
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("freshness: views: %w", err)
	}
	ss, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("freshness: subsystems: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return ss.Subsystems(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("freshness: subsystems: %w", err)
	}
	m := &monitoring{views: views, titles: make(map[string]string, len(recs))}
	for i := range recs {
		m.titles[recs[i].Key] = recs[i].Title
	}
	return m, nil
}

// sentence returns the monitoring sentence of the document, "" when no scope is reported.
func (m *monitoring) sentence(ctx context.Context, docUID string) (string, error) {
	if m.views == nil {
		return "", nil
	}
	rows, err := pageAll(func(p store.Page) ([]store.CochangeRecord, store.Cursor, error) {
		return m.views.Cochange(ctx, docUID, p)
	})
	if err != nil {
		return "", fmt.Errorf("cochange: %w", err)
	}
	stats := make([]decay.Stat, len(rows))
	for i := range rows {
		r := &rows[i]
		stats[i] = decay.Stat{
			Kind: string(r.ScopeKind), ID: r.ScopeID, N: r.ScopeChanges, K: r.CoUpdates,
			M: r.MissedSinceDocChange, P: r.PUpdate, Lift: r.Lift,
		}
	}
	_, from, ok := decay.MaxRisk(stats)
	if !ok {
		return "", nil
	}
	title := from.ID
	if t := m.titles[from.ID]; t != "" && from.Kind == decay.ScopeSubsystem {
		title = t
	}
	return decay.Sentence(from, title), nil
}

type monitoringJSON struct {
	Sentence string `json:"sentence"`
	Basis    string `json:"basis"`
}

// withMonitoring appends the "monitoring" object to the explanation JSON object, keeping every other byte (the
// freshness golden explanations stay as they are when there is no sentence).
func withMonitoring(explanation []byte, sentence string) ([]byte, error) {
	if sentence == "" {
		return explanation, nil
	}
	body := bytes.TrimRight(explanation, " \n\t")
	if len(body) < 2 || body[len(body)-1] != '}' {
		return nil, fmt.Errorf("explanation is not a JSON object")
	}
	add, err := json.Marshal(monitoringJSON{Sentence: sentence, Basis: "inferred"})
	if err != nil {
		return nil, err
	}
	sep := ","
	if bytes.HasSuffix(bytes.TrimRight(body[:len(body)-1], " \n\t"), []byte("{")) {
		sep = ""
	}
	out := append([]byte{}, body[:len(body)-1]...)
	out = append(out, sep...)
	out = append(out, `"monitoring":`...)
	out = append(out, add...)
	return append(out, '}'), nil
}
