# fp-54a: the AI router pre-empts background work for work someone is waiting on

Supersedes m89-02 decision 5 ("no pre-emption") on the plumbd side. Spec: APP_DESIGN §11.2 ("interactive work cancels
it (job re-queued)"), §11.5; audit item B21.

1. **What pre-empts what.** Foreground = `PriorityInteractive` and `PriorityVisible` (someone is looking at the screen
   that needs the answer; the same line `Conditions.Allows` already draws). Foreground work pre-empts background work
   (inbox, agent review, backfill, speculative). Foreground never pre-empts foreground: a question does not stop the
   summary of the document on screen.
2. **When.** Pump's second pass (`preemptLocked`): a runnable foreground job that no worker was offered goes to the
   first attached worker, in registration order, that may run it and holds only background claims. An idle worker is
   always preferred (the first pass offers to idle workers first). A background `Claim` pumps too, so a question that
   arrived after the background offer was made pre-empts at the claim instead of waiting for the job to finish.
3. **How (cooperative, never a kill).** The background job's claim is released in the store (`state = queued`, no
   worker, no lease, no `not_before`) and the foreground offer goes to that worker in the same pump. The worker learns
   through the existing path: its next `ai.job.progress` and `ai.job.complete` for the old job are refused
   (`ErrNotClaimable`, `accepted: false` on the wire). No new op, no wire change.
4. **No attempt is lost.** Pre-emption gives back the attempt the claim counted (`attempts - 1`) and adds no back-off,
   so repeated pre-emption can never push a job past `MaxAttempts`; it resumes as soon as a worker is free.
5. **Never answered twice.** `Complete` gives up the in-memory claim before it stores anything; pre-emption only takes
   claims a worker still holds in memory. A job pre-empted before that point is re-queued and its late answer refused;
   one whose answer is being stored cannot be pre-empted. A claim the store no longer gives to the worker (lease ran out
   and another worker took it, or the job is gone) is dropped from memory instead of released. The release is
   conditional (`state = claimed AND worker_id = ? AND priority > visible`), so a job re-queued meanwhile at a more
   urgent priority is kept, and the worker is then not pre-empted.
6. **Stale queue snapshot.** Pump reads the queue before taking the router lock; before pre-empting, the foreground
   job's state is re-read under the lock (`runnableNow`), so a question already answered never pre-empts anything.
7. **Side fix.** `Complete` with a job the store no longer gives the worker used to leave the job in the worker's
   in-memory claims for good (the worker was never offered work again). The claim is now dropped first.
