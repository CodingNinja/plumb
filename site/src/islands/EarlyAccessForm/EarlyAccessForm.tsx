// The early-access form (BRIEF 8.6). It is a real <form>: with script off it validates natively and posts to the
// endpoint; with script on it validates on submit and on blur (never while typing), sends JSON, and replaces itself
// with the confirmation. Every word comes from src/copy/earlyAccess.ts.
import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { earlyAccess } from "../../copy/earlyAccess.ts";
import { asProfile, submitEarlyAccess, validateEmail, type Failure, type Profile } from "../../lib/earlyAccess.ts";
import "./EarlyAccessForm.css";

const copy = earlyAccess;

interface Props {
  /** Where the form posts (PUBLIC_EARLY_ACCESS_ENDPOINT, read at build time by the page). */
  endpoint: string;
}

/** A failure mark with its sentence beside it: the colour never carries the meaning alone. */
function Problem({ id, children }: { id?: string; children: ReactNode }) {
  return (
    <p className="ea-problem" id={id}>
      <span className="pl-tone-act">
        <svg className="pl-mark" aria-hidden="true" focusable="false"><use href="#m-needs-a-look" /></svg>
      </span>
      <span>{children}</span>
    </p>
  );
}

function Confirmation({ email }: { email: string }) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);
  const [before, after] = copy.success.body.split("{email}");
  return (
    <div className="ea-done">
      <h2 ref={heading} tabIndex={-1} className="t-web-h2 ea-done__title">{copy.success.title}</h2>
      <p className="t-web-body ea-done__body">{before}<strong className="ea-done__email">{email}</strong>{after}</p>
      <a className="pl-button pl-button--secondary" href={copy.success.back.href}>{copy.success.back.label}</a>
    </div>
  );
}

export default function EarlyAccessForm({ endpoint }: Props) {
  // Fixed ids: the page has one form, and the server and the browser must agree on them when it wakes up.
  const emailId = "ea-email";
  const errorId = "ea-email-error";
  const helpId = "ea-profile-help";
  const emailRef = useRef<HTMLInputElement>(null);
  const retryRef = useRef<HTMLButtonElement>(null);
  const [email, setEmail] = useState("");
  const [profile, setProfile] = useState<Profile>("none");
  const [trap, setTrap] = useState("");
  const [sending, setSending] = useState(false);
  const [fieldError, setFieldError] = useState<"empty" | "invalid" | null>(null);
  const [sendError, setSendError] = useState<"offline" | "server" | null>(null);
  const [sentTo, setSentTo] = useState<string | null>(null);
  // Native validation stays on until script runs, so the form works without it.
  const [scripted, setScripted] = useState(false);
  useEffect(() => setScripted(true), []);
  // After a failed send the button that was pressed is disabled and drops focus: put it on Try Again instead.
  useEffect(() => {
    if (sendError) retryRef.current?.focus();
  }, [sendError]);

  if (sentTo !== null) return <Confirmation email={sentTo} />;

  async function send() {
    const bad = validateEmail(email);
    if (bad) {
      setFieldError(bad);
      emailRef.current?.focus();
      return;
    }
    setFieldError(null);
    setSendError(null);
    setSending(true);
    const outcome = await submitEarlyAccess({ email, profile, trap }, { endpoint });
    setSending(false);
    if (outcome.ok) return setSentTo(outcome.email);
    const failure: Failure = outcome.failure;
    if (failure === "offline" || failure === "server") return setSendError(failure);
    setFieldError(failure);
    emailRef.current?.focus();
  }

  return (
    <>
    <p className="t-web-lead ea-lead">{copy.lead}</p>
    <form className="ea-form" method="post" action={endpoint} noValidate={scripted} onSubmit={(e) => {
        e.preventDefault();
        if (!sending) void send();
      }} aria-busy={sending}>
      <div className="ea-field">
        <label className="ea-label" htmlFor={emailId}>{copy.form.email.label}</label>
        <input
          ref={emailRef}
          id={emailId}
          name="email"
          type="email"
          required
          autoComplete="email"
          autoCapitalize="none"
          spellcheck={false}
          inputMode="email"
          placeholder={copy.form.email.placeholder}
          className="ea-input"
          value={email}
          aria-invalid={fieldError ? true : undefined}
          aria-describedby={fieldError ? errorId : undefined}
          onInput={(e) => {
            const value = e.currentTarget.value;
            setEmail(value);
            // An error clears as soon as the address is fine; a new one is never raised while typing.
            if (fieldError && !validateEmail(value)) setFieldError(null);
          }}
          onBlur={() => {
            // Leaving an empty field is not a mistake yet; only a wrong address is reported on blur.
            if (email.trim() && scripted) setFieldError(validateEmail(email));
          }}
        />
        <div aria-live="polite" className="ea-live">
          {fieldError && <Problem id={errorId}>{copy.errors[fieldError]}</Problem>}
        </div>
      </div>

      <fieldset className="ea-field ea-choice" aria-describedby={helpId}>
        <legend className="ea-label">{copy.form.profile.label}</legend>
        <p className="ea-help" id={helpId}>{copy.form.profile.help}</p>
        <div className="ea-options">
          {copy.form.profile.options.map((o) => (
            <label className="ea-option" key={o.id}>
              <input type="radio" name="profile" value={o.id} checked={profile === o.id} onChange={() => setProfile(asProfile(o.id))} />
              <span>{o.label}</span>
            </label>
          ))}
        </div>
      </fieldset>

      {/* The trap for scripts: people never see it or reach it by keyboard. */}
      <div className="ea-trap" aria-hidden="true">
        <input type="text" name="website" tabIndex={-1} autoComplete="off" value={trap} onInput={(e) => setTrap(e.currentTarget.value)} />
      </div>

      <div className="ea-actions">
        <button type="submit" className="pl-button pl-button--prominent" disabled={sending}>
          {sending ? copy.form.sending : copy.form.submit}
        </button>
      </div>

      <div aria-live="polite" className="ea-live">
        {sendError && (
          <div className="ea-failed">
            <Problem>{copy.errors[sendError]}</Problem>
            <button ref={retryRef} type="button" className="pl-button pl-button--secondary" disabled={sending} onClick={() => void send()}>
              {copy.errors.retry}
            </button>
          </div>
        )}
      </div>

      <p className="t-web-small ea-note">
        {copy.form.privacy.before}
        <a className="pl-link" href={copy.form.privacy.href}>{copy.form.privacy.link}</a>
      </p>
    </form>
    </>
  );
}
