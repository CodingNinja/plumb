interface ImportMetaEnv {
  /** "true" opens accounts: the header shows the sign-in link and /signin, /signup leave their closed state. */
  readonly PUBLIC_ACCOUNTS_OPEN?: string;
  /** Where the early-access form posts JSON {email, profile}. Empty: the page shows its closed state. */
  readonly PUBLIC_EARLY_ACCESS_ENDPOINT?: string;
}
