# fp-02: Remove takes away only the links this copy of Plumb made

Date: 2026-11-28 · Ticket: fp-02 · Status: decided (builder, follows finish-plan fp-02)

**Choice.** Settings > AI assistants & API > Remove judges each link in `~/.local/bin` by where it really points:
the target's folder, with `..` and symbolic links resolved, must be this copy's own `Contents/Helpers` folder
(`AgentsCommandLineModel.helpers`). Only those links are removed.

- A link into any other `*.app/Contents/Helpers/` is another copy of Plumb (for example `/Applications/Plumb.app`
  while a development build runs). It is kept, and the message names that copy and the next step: "open that copy
  and press Remove there".
- A real file, or a link to anything else, is kept with the existing "Plumb didn't create it" sentence.
- A removal the system refuses is reported in red with "Couldn't remove ... Check that you're allowed to change
  that folder, then try again."

**Why.** The old rule (target contains `.app/Contents/Helpers/`) let a Debug build delete the installed app's
links (audit A13/E13). Mac convention is that an app uninstalls only what it installed; another copy owns its own.
