// Sign-in and sign-up page words. Accounts are not open yet (BRIEF section 8.6): these pages show the closed state.
// Written by the lead; builders place them and do not rewrite them.
export const account = {
  signIn: {
    meta: { title: "Sign in to Plumb", description: "Accounts on this website aren't open yet. Plumb for Mac works without one." },
    title: "Accounts aren't open yet.",
    body: "Plumb for Mac works without an account. Accounts on this website open later, and this is where you'll sign in.",
  },
  signUp: {
    meta: { title: "Create a Plumb account", description: "Accounts on this website aren't open yet. Plumb for Mac works without one." },
    title: "Accounts aren't open yet.",
    body: "Plumb for Mac works without an account. Accounts on this website open later, and this is where you'll create one.",
  },
  action: { label: "Get early access", href: "/early-access" },
  home: { label: "Back to the home page", href: "/" },
} as const;

export const notFound = {
  meta: { title: "Page not found", description: "This page isn't here." },
  title: "This page isn't here.",
  body: "The link may be old, or the address may have a typo.",
  actions: [
    { label: "Go to the home page", href: "/" },
    { label: "See how Plumb works", href: "/how-it-works" },
  ],
} as const;
