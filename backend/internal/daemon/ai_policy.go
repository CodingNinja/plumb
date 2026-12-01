package daemon

import (
	"context"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/intelligence"
)

// aiTaskKeys maps each AI task switch in Settings to the router tasks it controls. Tasks with no switch (the
// answers the person asks for directly) are always on while AI is on.
var aiTaskKeys = map[string][]intelligence.TaskID{
	cs.AITaskClassify:       {intelligence.TaskAttributionTriage},
	cs.AITaskSummaries:      {intelligence.TaskDocSummarize},
	cs.AITaskChangeExplain:  {intelligence.TaskChangeExplain},
	cs.AITaskDuplicates:     {intelligence.TaskDuplicateAdjudicate},
	cs.AITaskClaimJudgement: {intelligence.TaskContradictionCheck, intelligence.TaskAttributionReview},
}

// aiPolicy is a repository's AI policy from the settings: off when the service's ai.enabled or the repository's
// ai.repo_enabled is off; individual tasks off per ai.task.*; skip instead of queue per ai.queue_when_unavailable;
// on-device only unless the repository's ai.on_device_only is off. A repository that is not open keeps the
// service's answer.
func (d *Daemon) aiPolicy(_ context.Context, repoID string) intelligence.Policy {
	p := intelligence.DefaultPolicy
	if m := d.ai.tasksOff.Load(); m != nil {
		p.TasksOff = *m
	}
	if d.ai.queueSkip.Load() {
		p.WhenUnavailable = intelligence.FallbackSkip
	}
	if d.ai.off.Load() {
		p.Enabled = false
	} else if rt := d.runtimeOf(repoID); rt != nil {
		v := rt.values()
		if on, ok := v[cs.AIRepoEnabled].(bool); ok && !on {
			p.Enabled = false
		}
		if on, ok := v[cs.AIOnDeviceOnly].(bool); ok && !on {
			p.OnDeviceOnly = false
		}
	}
	return p
}

// applyAISettings applies the service's ai.enabled, the per-task switches and the queue-or-skip choice.
func (d *Daemon) applyAISettings(m map[string]any) {
	on, ok := m[cs.AIEnabled].(bool)
	d.ai.off.Store(ok && !on)
	off := map[intelligence.TaskID]bool{}
	for key, tasks := range aiTaskKeys {
		if v, ok := m[key].(bool); ok && !v {
			for _, t := range tasks {
				off[t] = true
			}
		}
	}
	d.ai.tasksOff.Store(&off)
	s, _ := m[cs.AIQueueWhenUnavailable].(string)
	d.ai.queueSkip.Store(s == cs.AISkip)
}
