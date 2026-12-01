package intelligence

// SkipTaskOff is the skip reason when the person turned this kind of AI task off in Settings. Clients show it as
// "Turned off in Settings".
const SkipTaskOff = "task_off"

// TaskOn reports whether the person has left a task's switch on (Policy.TasksOff lists the tasks switched off).
func (p Policy) TaskOn(t TaskID) bool { return !p.TasksOff[t] }
