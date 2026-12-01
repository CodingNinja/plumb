// Words for the live example on the home page (BRIEF section 8.3). Written by the lead.
// {placeholders} are filled by the example's code. Builders place these words and do not rewrite them.
export const demo = {
  title: "Try it: change the code and watch the document.",
  intro: "This is a small example project, not your data. The check running here is the idea behind Plumb at toy size: it reads what the document says, then looks for it in the code.",
  windowTitle: "Example project",
  document: {
    label: "The document",
    path: "docs/trim-sensor.md",
    title: "Trim sensor guide",
    // One sentence per line. Backticks mark what the check reads. {symbol}, {file} and {value} change when the
    // visitor presses "Fix it in the document".
    lines: [
      "The gateway reads the trim sensor at `POLL_HZ` = `{value}` times a second.",
      "Each reading is decoded by `{symbol}()`.",
      "Settings live in `{file}`.",
    ],
  },
  code: {
    label: "The code",
    path: "src/gateway.c",
    filesLabel: "Files in the project",
  },
  // What a teammate or an AI tool might do. Each is a toggle button; pressing it again undoes it.
  changesLabel: "Change something, the way a teammate or an AI tool might",
  changes: [
    { id: "rename", label: "Rename the function", undo: "Undo the rename", done: "Renamed parse_packet_v1 to parse_packet_v2 in the code." },
    { id: "delete", label: "Delete the settings file", undo: "Put the settings file back", done: "Deleted config/trim.toml from the project." },
    { id: "speed", label: "Read the sensor faster", undo: "Go back to the old speed", done: "Changed POLL_HZ from 10 to 20 in the code." },
  ],
  reset: "Start again",
  status: {
    upToDate: { word: "Up to date", help: "Everything this document says matches the code. Nothing needs you." },
    checking: { word: "Checking…", help: "Plumb is comparing the document with the code." },
    needsALook: { word: "Needs a look", help: "Something this document says is no longer true." },
    countOne: "1 thing needs you",
    countMany: "{count} things need you",
  },
  findings: {
    symbol: {
      urgency: "Fix soon",
      title: "trim-sensor.md mentions a function that no longer exists",
      body: "Line 2 says readings are decoded by {old}(). The code has no function with that name. The closest is {new}(). Anyone following the guide, a person or an AI agent, hits a dead end.",
    },
    file: {
      urgency: "Fix soon",
      title: "trim-sensor.md mentions a file that was deleted",
      body: "Line 3 points to {old}. That file is no longer in the project. Anyone looking for the settings won't find them.",
    },
    value: {
      urgency: "Worth fixing",
      title: "trim-sensor.md gives a number the code no longer uses",
      body: "Line 1 says the sensor is read {old} times a second. The code now sets POLL_HZ to {new}. Readers will plan around the wrong speed.",
    },
    state: "Checked",
    stateHelp: "Plumb checked this directly in your files. It is not a guess.",
    urgencyHelp: {
      "Fix soon": "How much this matters: important. People or AI agents will be misled if it stays.",
      "Worth fixing": "How much this matters: worth fixing when you are next working in this area.",
    },
    done: "Update or remove the mention. This card closes by itself.",
    evidenceLabel: "Evidence",
    evidenceKinds: { doc: "File", code: "Code", missing: "Missing" },
    fix: "Fix it in the document",
    fixHelp: "In Plumb you fix this in your own editor, or hand the fix to your AI tool. Plumb never changes your files itself.",
    fixed: "Fixed. Plumb noticed by itself.",
  },
  empty: {
    title: "Nothing needs you",
    body: "The document and the code agree. Change something on the left to see what Plumb does.",
  },
  // Read out by screen readers when the list changes.
  announce: {
    found: "{count} new. {title}",
    cleared: "Fixed. Nothing needs you.",
  },
  noScript: "This example needs JavaScript. Without it, here is what it shows: the document and the code agree, so nothing needs you.",
} as const;
