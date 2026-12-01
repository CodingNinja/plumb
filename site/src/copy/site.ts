import publicSite from "../../../config/public-site.json";

// Words used on every page. Written by the lead; builders place them and do not rewrite them.
export const site = {
  name: "Plumb",
  tagline: "Keep your repository's knowledge true.",
  description:
    "Plumb is a Mac app that checks your project's documents against its code and tells you, in plain words, when one stops being true.",
  // The one public domain lives in config/public-site.json (decisions/0007).
  url: `https://${publicSite.domain}`,
  iconAlt: "Plumb app icon: three layers of paper on a golden plumb line.",
  skipLink: "Skip to content",
  homeLabel: "Plumb home",
  nav: [
    { label: "How it works", href: "/how-it-works" },
    { label: "Docs", href: "/docs" },
    { label: "Privacy", href: "/privacy" },
  ],
  // The repository link, last in the nav with GitHub's mark, as open-source projects show it.
  github: { label: "GitHub", help: "Plumb's code and documentation on GitHub" },
  navLabel: "Main",
  menuOpen: "Open menu",
  menuClose: "Close menu",
  // The header's one button: Download once there is a release people may install (src/lib/release.json), early
  // access until then.
  cta: { label: "Get early access", href: "/early-access" },
  ctaReleased: { label: "Download", href: "/download" },
  footer: {
    line: "Plumb is a Mac app. It needs macOS 26 or later.",
    navLabel: "Footer",
    links: [
      { label: "How it works", href: "/how-it-works" },
      { label: "Documentation", href: "/docs" },
      { label: "The privacy promise", href: "/privacy" },
      { label: "Get early access", href: "/early-access" },
      { label: "GitHub", href: "github" },
    ],
    legal: "© 2026 Plumb. Mac and macOS are trademarks of Apple Inc.",
  },
} as const;
