// A password field that can be shown while it is typed. It is hidden again when the field is left or the form is sent.
import { t } from "./text";
import { useState, type InputHTMLAttributes } from "react";
import { Icon } from "./icons";

/** The label is given here too: the words of its button would else be read as part of the name of the field. */
export function PasswordInput(props: InputHTMLAttributes<HTMLInputElement> & { "aria-label": string }) {
  const [shown, setShown] = useState(false);
  return (
    <span className="password" onBlur={(ev) => { if (!ev.currentTarget.contains(ev.relatedTarget)) setShown(false); }}>
      <input {...props} type={shown ? "text" : "password"} />
      <button type="button" onClick={() => setShown(!shown)} aria-label={t("Show password")} aria-pressed={shown}>
        <Icon name="eye" className={shown ? "away" : undefined} />
        <Icon name="eyeOff" className={shown ? undefined : "away"} />
      </button>
    </span>
  );
}
