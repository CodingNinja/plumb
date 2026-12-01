/// PlumbShell: the Mac shell of Plumb as a client of plumb.v1 (AM1 §7): window and sidebar models, Today and
/// triage, menus and shortcuts, the menu bar extra and notification delivery. Every fact comes from plumbd through
/// a `ShellBackend`; nothing here reads repository files, SQLite or markdown.
///
/// Layout (decisions/m7a-01-layout-contract.md): `Core/` holds the contracts every area builds on
/// (`ShellBackend`, `ShellTopic`, `ShellError`, `WriteMetaFactory`, `ShellLaunchOptions`, `WindowRoute`,
/// `SidebarDestination`, `TriageTarget`, `DocumentOpening`, `EditorOpening`, `ShellEnvironment`); each area has
/// its own folder and its own String Catalog in `Resources/<Area>.xcstrings`, read through `ShellText`.
public enum PlumbShell {}
