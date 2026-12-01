package judge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"plumb.app/backend/internal/engines/judged"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/intelligence"
)

// Contradictions is the running app's tripwires.Judge (fq-10): it asks the on-device model, through the AI router's
// contradiction.check task, whether a change that uses a word a decision watches for really goes against the
// decision. The decision's own sentences are side "a", the change side "b".
//
// It never waits for the model: a derive pass takes the router's stored answer when there is one (the router's
// result cache is the durable verdict store, keyed by the question's content, so an unchanged change is never asked
// twice and an answer outlives a restart and a rebuild), and otherwise queues the question and answers
// *tripwires.Wait, so the hit shows as waiting to be checked. The next pass uses the answer.
//
// Hosted stays off: the router offers jobs only to workers its policy allows, on-device only in v1.
type Contradictions struct {
	// Router is the daemon's AI router; nil when AI is off (every keyword hit then waits, "AI is off").
	Router *intelligence.Router
	// RepoID is the repository the questions are for (the router's policy is per repository).
	RepoID string
}

// The bounds of one question: contradiction.check takes at most MaxEvidence items, one of which is the change.
const (
	maxDecisionSentences = 11
	maxEvidenceText      = 400
)

// ContradictionInput is the contradiction.check question for one change: the decision's sentences (side "a", at
// most maxDecisionSentences) and the change (side "b"). Its hash reads only the words and the file's path, so a
// line moving or another part of the file changing does not ask again. nil when the decision has no sentences.
func ContradictionInput(repoID string, d tripwires.Decision, h tripwires.Hit, change string) *intelligence.Input {
	in := &intelligence.Input{Task: intelligence.TaskContradictionCheck, RepoID: repoID}
	for i, s := range d.Sentences {
		if len(in.Evidence) == maxDecisionSentences {
			break
		}
		if s = strings.TrimSpace(s); s != "" {
			in.Evidence = append(in.Evidence, intelligence.Evidence{
				Ref: fmt.Sprintf("decision:%s#S%d", d.Key, i+1), Text: clip(s, maxEvidenceText), Role: "a",
			})
		}
	}
	change = strings.TrimSpace(change)
	if len(in.Evidence) == 0 || change == "" {
		return nil
	}
	in.Evidence = append(in.Evidence, intelligence.Evidence{Ref: "doc:" + h.Path, Text: clip(change, maxEvidenceText), Role: "b"})
	sum := sha256.Sum256([]byte(in.Hash()))
	in.Subject = intelligence.Subject{Kind: "decision_watch", ID: d.Key + "|" + h.Path + "|" + hex.EncodeToString(sum[:8])}
	return in
}

// Contradicts implements tripwires.Judge.
func (c Contradictions) Contradicts(ctx context.Context, d tripwires.Decision, h tripwires.Hit, change string) (tripwires.Contradiction, bool, error) {
	if c.Router == nil {
		return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: judged.WaitAIOff}
	}
	in := ContradictionInput(c.RepoID, d, h, change)
	if in == nil {
		return tripwires.Contradiction{}, false, nil // no decision words to go against
	}
	spec, _ := intelligence.Lookup(in.Task)
	hash := in.Hash()
	st := c.Router.Store()
	res, ok, err := st.CachedResult(ctx, in.Task, spec.PromptVersion, hash, "")
	if err != nil {
		return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: judged.WaitFailed}
	}
	if !ok {
		// A newer model generation registered: the older answer stands until the new one recomputes it.
		if res, ok, err = st.SupersededResult(ctx, in.Task, spec.PromptVersion, hash, ""); err == nil && ok {
			_, _ = c.Router.Enqueue(ctx, in, -1)
		}
	}
	if ok {
		return answer(d, in, res)
	}
	e, _, err := c.Router.EnqueueChanged(ctx, in, -1)
	switch {
	case err != nil:
		return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: judged.WaitFailed}
	case e.Route == intelligence.RouteSkipped && e.SkipReason == intelligence.SkipAIOff:
		return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: judged.WaitAIOff}
	case e.Route == intelligence.RouteSkipped:
		return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: judged.WaitNoModel}
	}
	reason := tripwires.WaitQueued
	switch c.Router.WaitReason(ctx, c.RepoID) {
	case intelligence.WaitAIOff:
		reason = judged.WaitAIOff
	case intelligence.WaitNoWorker:
		reason = judged.WaitNoModel
	case intelligence.WaitModelNotReady:
		reason = judged.WaitModelNotReady
	}
	return tripwires.Contradiction{}, false, &tripwires.Wait{Reason: reason}
}

// answer reads a stored contradiction.check answer: only "contradict" that cites one of the decision's sentences is
// a conflict (that sentence, whole, and the model's why). Compatible, a different scope or time, and unclear are not.
func answer(d tripwires.Decision, in *intelligence.Input, res *intelligence.Result) (tripwires.Contradiction, bool, error) {
	var out intelligence.ContradictionCheck
	if err := json.Unmarshal(res.Output, &out); err != nil || out.Verdict != intelligence.ContradictionContradict {
		return tripwires.Contradiction{}, false, nil
	}
	why := strings.TrimSpace(out.Reasoning)
	for _, i := range out.CitedEvidence {
		if i < 0 || i >= len(in.Evidence) || in.Evidence[i].Role != "a" || why == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(in.Evidence[i].Ref[strings.LastIndex(in.Evidence[i].Ref, "#S"):], "#S%d", &n); err == nil &&
			n >= 1 && n <= len(d.Sentences) {
			return tripwires.Contradiction{Sentence: d.Sentences[n-1], Why: why}, true, nil
		}
	}
	return tripwires.Contradiction{}, false, nil
}
