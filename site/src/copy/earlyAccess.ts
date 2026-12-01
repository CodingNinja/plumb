// "Get early access" page words, every state. Written by the lead; builders place them and do not rewrite them.
export const earlyAccess = {
  meta: {
    title: "Get early access to Plumb",
    description: "Plumb is being built now. Leave your email address and we'll write once, when it's ready for you to try.",
  },
  title: "Get early access",
  lead: "Plumb is being built now. Leave your email address and we'll write once, when it's ready for you to try.",
  form: {
    email: { label: "Email address", placeholder: "name@example.com" },
    profile: {
      label: "How will you use Plumb?",
      help: "Optional. It helps us know who Plumb is for.",
      options: [
        { id: "none", label: "I'd rather not say" },
        { id: "developer", label: "I'm a developer" },
        { id: "plain", label: "I'm not technical" },
      ],
    },
    submit: "Ask for early access",
    sending: "Sending…",
    privacy: { before: "We keep your address only to write to you about Plumb. ", link: "Read the privacy promise", href: "/privacy" },
  },
  success: {
    title: "You're on the list.",
    body: "We'll write to {email} once, when Plumb is ready to try. Nothing else.",
    back: { label: "Back to the home page", href: "/" },
  },
  errors: {
    empty: "Enter your email address.",
    invalid: "That doesn't look like an email address. Check it and try again.",
    offline: "We couldn't reach the server, so your address wasn't saved. Check your connection and try again.",
    server: "Something went wrong on our side, so your address wasn't saved. Try again in a few minutes.",
    retry: "Try Again",
  },
  // Shown instead of the form when the site was built without an address to send to (BRIEF section 8.6).
  closed: {
    title: "Early access isn't open yet.",
    body: "Plumb is still being built. When early access opens, this page will take your name.",
    back: { label: "See how Plumb works", href: "/how-it-works" },
  },
  requirement: "Plumb needs a Mac with macOS 26 or later.",
} as const;
