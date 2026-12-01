// "Download" page words. The version, size and notes come from the release (src/lib/release.ts); these are the
// sentences around them. {version}, {size} and {os} are filled in by the page.
export const download = {
  meta: {
    title: "Download Plumb for Mac",
    description: "Download Plumb, the Mac app that checks your project's documents against its code and tells you when one stops being true.",
  },
  title: "Download Plumb",
  ready: {
    lead: "Version {version} for Mac.",
    button: "Download Plumb",
    buttonHelp: "Downloads Plumb {version}, {size}, as a disk image. Open it and drag Plumb into your Applications folder.",
    requirement: "Plumb needs macOS {os} or newer.",
    size: "The download is {size}.",
    released: "Released on {date}.",
    updates: "Once it is installed, Plumb tells you when a newer version is ready.",
    notesTitle: "What's new in this version",
  },
  // Shown while there is no release people may be given (before the first one, or while one is not signed yet).
  notReady: {
    title: "Plumb isn't ready to download yet.",
    body: "There is no version for you to install yet. Ask for early access and we'll write once, when there is. If you're a developer, you can build Plumb from its code on GitHub today.",
    action: { label: "Get early access", href: "/early-access" },
    source: { label: "Build it from source", path: "README.md", hash: "#build" },
  },
  privacy: { before: "Plumb checks your files on your Mac and uploads nothing. ", link: "Read the privacy promise", href: "/privacy" },
} as const;
