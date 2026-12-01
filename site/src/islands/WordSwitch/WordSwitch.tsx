// The word switch (BRIEF 8.2, Audience): the same sample Today list in the two registers Plumb speaks, chosen with a
// two-option radio group. "I'm not technical" is selected first. Changing it cross-fades the words
// (ds-duration-quick; the reduced cross-fade under Reduce Motion) and nothing else moves: both versions share one
// grid cell, so the window keeps its height. With script off both versions show one after the other, each labelled
// with its option (WordSwitch.css, scripting: none). Every word comes from src/copy/home.ts.
import { useId, useState } from "react";
import { home } from "../../copy/home.ts";
import { demo } from "../../copy/demo.ts";
import { urgencyMark, type MarkName } from "../../lib/marks.ts";
import { Mark, cx } from "../TruthDemo/parts.tsx";
import "./WordSwitch.css";

const a = home.audience;
type Choice = (typeof a.options)[number]["id"];

/** The urgency word that opens a row's meta line ("Fix soon · branch main"): its mark leads the row. */
function markOf(meta: string): MarkName {
  return urgencyMark(meta.split(" · ")[0] ?? "");
}

export default function WordSwitch() {
  const id = useId();
  const [choice, setChoice] = useState<Choice>(a.options[0].id);
  return (
    <div className="ws">
      <fieldset className="ws__switch">
        <legend className="ws__legend">{a.switchLabel}</legend>
        <div className="ws__segments">
          {a.options.map((o) => (
            <label key={o.id} className={cx("ws__segment", choice === o.id && "is-on")}>
              <input type="radio" name={`${id}-register`} value={o.id} checked={choice === o.id} onChange={() => setChoice(o.id)} />
              <span>{o.label}</span>
            </label>
          ))}
        </div>
      </fieldset>

      <div className="pl-window pl-root pl-window--showcase ws__window" role="group" aria-labelledby={`${id}-title`}>
        <div className="pl-window__bar">
          <span className="pl-window__lights" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span className="pl-window__title" id={`${id}-title`}>
            {demo.windowTitle}
          </span>
        </div>
        <div className="pl-window__body ws__body">
          <div className="ws__versions">
            {a.options.map((o) => {
              const v = a.sample[o.id];
              return (
                <div key={o.id} className={cx("ws__version", choice === o.id && "is-on")}>
                  <p className="ws__label">{o.label}</p>
                  <p className="ws__headline">{v.headline}</p>
                  <ul className="ws__rows">
                    {v.rows.map((r) => (
                      <li key={r.title} className="ws__row">
                        <Mark name={markOf(r.meta)} size={12} />
                        <span className="ws__text">
                          <span className="ws__title">{r.title}</span>
                          <span className="ws__meta">{r.meta}</span>
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}
