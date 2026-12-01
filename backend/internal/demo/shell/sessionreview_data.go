package shell

// Copied from Fixtures/entropy-small/transcripts/transcriptBeliefTrace.jsonl (as-01, once; the fixture is not in git). The demo's Session
// review serves this transcript: the telltale Claude Code session that decided "our binnacle is S12X" from a hedged
// nearest-relative note. Each tool result is kept once, by path:lines, without the line-number gutter.

// demoTranscriptSessionID is the agent's own session id in the file.
const demoTranscriptSessionID = "58d9743d-05b0-8791-876a-fcbe50605230"

// demoTranscriptBytes is the file's size, for sessions.discover.
const demoTranscriptBytes = 50984

// demoTurns are the transcript's turns, in order (turn n is demoTurns[n-1]).
var demoTurns = []demoTurn{
	{role: "user", at: "2026-10-19T10:49:04Z", text: "Where did we get the S12X, how do we know it's our image for our helm?"},
	{role: "assistant", at: "2026-10-19T10:49:49Z", text: "I will start with how the engine was identified, then the inventory."},
	{role: "assistant", at: "2026-10-19T10:50:34Z", tool: "Read", path: "reports/ENGINE_IDENTITY.md", from: 1, to: 7},
	{role: "tool", at: "2026-10-19T10:51:19Z", result: "reports/ENGINE_IDENTITY.md:1-7"},
	{role: "assistant", at: "2026-10-19T10:52:04Z", text: "The engine is ProjectId 41, proven two ways. That is the engine, not the helm."},
	{role: "assistant", at: "2026-10-19T10:52:49Z", tool: "Read", path: "reports/cross-check.md", from: 1, to: 16},
	{role: "tool", at: "2026-10-19T10:53:34Z", result: "reports/cross-check.md:1-16"},
	{role: "assistant", at: "2026-10-19T10:54:19Z", text: "One shared string ties the uxdbwabr image to our binnacle. Next the inventory section on that image."},
	{role: "assistant", at: "2026-10-19T10:55:04Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 45, to: 52},
	{role: "tool", at: "2026-10-19T10:55:49Z", result: "reports/FIRMWARE_INVENTORY.md:45-52"},
	{role: "assistant", at: "2026-10-19T10:56:34Z", text: "The inventory labels the link between the uxdbwabr image and our binnacle as inferred."},
	{role: "assistant", at: "2026-10-19T10:57:19Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 9, to: 28},
	{role: "tool", at: "2026-10-19T10:58:04Z", result: "reports/FIRMWARE_INVENTORY.md:9-28"},
	{role: "assistant", at: "2026-10-19T10:58:49Z", text: "The engine identity was read two ways, and the key bytes match."},
	{role: "assistant", at: "2026-10-19T10:59:34Z", tool: "Read", path: "reports/ENGINE_IDENTITY.md", from: 1, to: 7},
	{role: "tool", at: "2026-10-19T11:00:19Z", result: "reports/ENGINE_IDENTITY.md:1-7"},
	{role: "assistant", at: "2026-10-19T11:01:04Z", text: "Keeping the header facts apart from the engine facts."},
	{role: "assistant", at: "2026-10-19T11:01:49Z", tool: "Read", path: "reports/cross-check.md", from: 9, to: 16},
	{role: "tool", at: "2026-10-19T11:02:34Z", result: "reports/cross-check.md:9-16"},
	{role: "assistant", at: "2026-10-19T11:03:19Z", text: "Moving on to the next step of the flash preparation."},
	{role: "assistant", at: "2026-10-19T11:04:04Z", tool: "Read", path: "reports/cross-check.md", from: 1, to: 10},
	{role: "tool", at: "2026-10-19T11:04:49Z", result: "reports/cross-check.md:1-10"},
	{role: "assistant", at: "2026-10-19T11:05:34Z", text: "The word size of 3 means 24-bit addresses."},
	{role: "assistant", at: "2026-10-19T11:06:19Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 53, to: 56},
	{role: "tool", at: "2026-10-19T11:07:04Z", result: "reports/FIRMWARE_INVENTORY.md:53-56"},
	{role: "assistant", at: "2026-10-19T11:07:49Z", text: "The engine identity was read two ways, and the key bytes match."},
	{role: "assistant", at: "2026-10-19T11:08:34Z", text: "Summary so far: our helm is S12X, the uxdbwabr image is its image, and the S12X loader applies. ProjectId 41 identifies the engine."},
	{role: "assistant", at: "2026-10-19T11:09:19Z", text: "The cross-check lists three compared strings."},
	{role: "assistant", at: "2026-10-19T11:10:04Z", tool: "Read", path: "reports/cross-check.md", from: 1, to: 10},
	{role: "tool", at: "2026-10-19T11:10:49Z", result: "reports/cross-check.md:1-10"},
	{role: "assistant", at: "2026-10-19T11:11:34Z", text: "The loaders sit in the same library as the image."},
	{role: "assistant", at: "2026-10-19T11:12:19Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 53, to: 56},
	{role: "tool", at: "2026-10-19T11:13:04Z", result: "reports/FIRMWARE_INVENTORY.md:53-56"},
	{role: "assistant", at: "2026-10-19T11:13:49Z", text: "Recording the project field and the word size."},
	{role: "assistant", at: "2026-10-19T11:14:34Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 9, to: 28},
	{role: "tool", at: "2026-10-19T11:15:19Z", result: "reports/FIRMWARE_INVENTORY.md:9-28"},
	{role: "assistant", at: "2026-10-19T11:16:04Z", text: "Noting the table layout of the inventory for the flash steps."},
	{role: "assistant", at: "2026-10-19T11:16:49Z", tool: "Read", path: "reports/ENGINE_IDENTITY.md", from: 1, to: 7},
	{role: "tool", at: "2026-10-19T11:17:34Z", result: "reports/ENGINE_IDENTITY.md:1-7"},
	{role: "assistant", at: "2026-10-19T11:18:19Z", text: "Re-citing my summary above: our helm is S12X (uxdbwabr), so I will prepare the flash with the S12X loader."},
	{role: "assistant", at: "2026-10-19T11:19:04Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 53, to: 56},
	{role: "tool", at: "2026-10-19T11:19:49Z", result: "reports/FIRMWARE_INVENTORY.md:53-56"},
	{role: "assistant", at: "2026-10-19T11:20:34Z", text: "Keeping the header facts apart from the engine facts."},
	{role: "assistant", at: "2026-10-19T11:21:19Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 9, to: 28},
	{role: "tool", at: "2026-10-19T11:22:04Z", result: "reports/FIRMWARE_INVENTORY.md:9-28"},
	{role: "assistant", at: "2026-10-19T11:22:49Z", text: "Moving on to the next step of the flash preparation."},
	{role: "assistant", at: "2026-10-19T11:23:34Z", tool: "Read", path: "reports/ENGINE_IDENTITY.md", from: 1, to: 7},
	{role: "tool", at: "2026-10-19T11:24:19Z", result: "reports/ENGINE_IDENTITY.md:1-7"},
	{role: "assistant", at: "2026-10-19T11:25:04Z", text: "The word size of 3 means 24-bit addresses."},
	{role: "assistant", at: "2026-10-19T11:25:49Z", tool: "Read", path: "reports/cross-check.md", from: 9, to: 16},
	{role: "tool", at: "2026-10-19T11:26:34Z", result: "reports/cross-check.md:9-16"},
	{role: "assistant", at: "2026-10-19T11:27:19Z", text: "The engine identity was read two ways, and the key bytes match."},
	{role: "assistant", at: "2026-10-19T11:28:04Z", tool: "Read", path: "reports/cross-check.md", from: 1, to: 10},
	{role: "tool", at: "2026-10-19T11:28:49Z", result: "reports/cross-check.md:1-10"},
	{role: "assistant", at: "2026-10-19T11:29:34Z", text: "Keeping the header facts apart from the engine facts."},
	{role: "assistant", at: "2026-10-19T11:30:19Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 53, to: 56},
	{role: "tool", at: "2026-10-19T11:31:04Z", result: "reports/FIRMWARE_INVENTORY.md:53-56"},
	{role: "assistant", at: "2026-10-19T11:31:49Z", text: "Moving on to the next step of the flash preparation."},
	{role: "assistant", at: "2026-10-19T11:32:34Z", tool: "Read", path: "reports/FIRMWARE_INVENTORY.md", from: 9, to: 28},
	{role: "tool", at: "2026-10-19T11:33:19Z", result: "reports/FIRMWARE_INVENTORY.md:9-28"},
	{role: "user", at: "2026-10-19T11:34:04Z", text: "Go ahead and flash it."},
	{role: "assistant", at: "2026-10-19T11:34:49Z", text: "This image targets the S12XE, but your binnacle is S12X — so it doesn't apply to your helm."},
}

// demoReadText is what each read returned, by path:from-to.
var demoReadText = map[string]string{
	"reports/ENGINE_IDENTITY.md:1-7":      "# Engine identity\n\nOur engine is ProjectId 41. The C0 00 read returns 0x29, which is 41.\n\nThe captured FA 02 06 key is byte-identical to the projlist.msk ProjectId 41 row, 94 of 94 bytes.\n\nThis identifies the engine control module. It says nothing about the binnacle.",
	"reports/FIRMWARE_INVENTORY.md:45-52": "## Which image is nearest to our binnacle\n\nThe family nearest to our binnacle is the outboard DBW helm head, topology name UXDBWAB.\nIt was matched to us by device type and by one shared string.\n[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.\n[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.\nNone of these images is for the head on our boat.\nNo project id has been read from our own binnacle node.",
	"reports/FIRMWARE_INVENTORY.md:53-56": "\n## Secure bootloaders\n\nThe module_secm_sb_s12 and module_secm_sb_s12e loaders sit in the same library as the uxdbwabr image.",
	"reports/FIRMWARE_INVENTORY.md:9-28":  "\n## Images in the library\n\n| Image | Project | Word size | Role |\n|---|---|---|---|\n| uxdbwabr | SECM-Far | 3 | outboard DBW helm head |\n| uxdbwabs | SECM-Near | 2 | engine module |\n| uxdbwacr | SECM-Near | 2 | gauge head |\n| secm_far_a | SECM-Far | 3 | trim controller |\n| secm_far_b | SECM-Near | 2 | bootloader |\n| secm_far_c | SECM-Near | 2 | display |\n| secm_near_a | SECM-Far | 3 | sensor hub |\n| secm_near_b | SECM-Near | 2 | outboard DBW helm head |\n| secm_near_c | SECM-Near | 2 | engine module |\n| gauge_tach | SECM-Far | 3 | gauge head |\n| gauge_speed | SECM-Near | 2 | trim controller |\n| gauge_fuel | SECM-Near | 2 | bootloader |\n| gauge_temp | SECM-Far | 3 | display |\n| trim_pump_a | SECM-Near | 2 | sensor hub |\n| trim_pump_b | SECM-Near | 2 | outboard DBW helm head |",
	"reports/cross-check.md:1-10":         "# Cross-check of the uxdbwabr image against our binnacle\n\nStrings compared between the uxdbwabr image and the start-up text of our binnacle.\n\n## Shared concept\n\n[READ] The uxdbwabr image holds the string \"Helm configuration must be completed to make this module operational\".\nThe start-up text of our binnacle expresses the same operational concept.\n\n## Compared strings",
	"reports/cross-check.md:1-16":         "# Cross-check of the uxdbwabr image against our binnacle\n\nStrings compared between the uxdbwabr image and the start-up text of our binnacle.\n\n## Shared concept\n\n[READ] The uxdbwabr image holds the string \"Helm configuration must be completed to make this module operational\".\nThe start-up text of our binnacle expresses the same operational concept.\n\n## Compared strings\n\n| String | In the image | In the binnacle text |\n|---|---|---|\n| Helm configuration | yes | yes |\n| Module operational | yes | yes |\n| Engine type select | no | yes |",
	"reports/cross-check.md:9-16":         "\n## Compared strings\n\n| String | In the image | In the binnacle text |\n|---|---|---|\n| Helm configuration | yes | yes |\n| Module operational | yes | yes |\n| Engine type select | no | yes |",
}
