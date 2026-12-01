# m89-04: AI judging surfaces

## Decisions
- Finding screen: duplicate and contradiction findings (rules duplication.exact/near, consistency.claim_value_conflict, the daemon's `evidence.TaskFor` list) get an AI reading under the item: verdict in plain words, where they differ / what decides it, reasoning, Hypothesis tag, Why? (model, instructions, date, 0 bytes). Never shown for other checks; AI off says so in one line.
- Copy for an AI Agent: a prompt drafted by `fix.prompt.draft` is asked for at visible priority when a finding is shown. Copying never waits: draft ready -> drafted text, then "Details from Plumb:" and Plumb's own prompt, with its own notice; otherwise Plumb's own prompt as before.
- Settings > Intelligence: switch for all AI (`ai.enabled`), one per repository (`ai.repo_enabled`), availability sentence from `ai.activity` workers, Router activity (every call, plain words, "0 bytes sent"), manual Update (no polling).
- Spec delta: "per-repo on-device only" is shown as fixed text ("Nothing leaves your Mac"), not a switch: v1 has no off-Mac route (Policy.OnDeviceOnly is always true), so a switch would be a control that does nothing. Revisit when a cloud tier exists.
- Questions gallery: no gallery screen existed; QuestionsGalleryView holds only the cards that work now ("How does ___ work?" -> `answer.cite` on subject area, folder path). Other cards arrive with the tasks that build them.
