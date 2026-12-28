// Settings (F5.26): how the pages look in this browser, the officer's own sign-in, and the keys. The role, the name and
// the certificate are not changed here: two other officers do that (FR-ADM-04).
import { t } from "./text";
import type { ReactNode } from "react";
import type { Me } from "./api";
import { formatDateTime, lastDay } from "./format";
import { ROLE_NAMES } from "./nav";
import { KEYS } from "./palette";
import { Renewal } from "./renew";
import type { Screen } from "./pages";
import { keepSetting, useSetting } from "./theme";
import { Card, Choice, Note, PageHead } from "./ui";

function Appearance() {
  const theme = useSetting("theme"), text = useSetting("text"), motion = useSetting("motion");
  return (
    <Card title={t("Appearance")} note={t("Kept in this browser only")}>
      <div className="form one">
        <Choice legend={t("Theme")} name="theme" value={theme} onChange={(v) => keepSetting("theme", v)}
          options={[["light", "Light"], ["dark", "Dark"], ["system", "As this computer"]]} />
        <Choice legend={t("Size of the page")} name="text" value={text} onChange={(v) => keepSetting("text", v)}
          options={[["normal", "Normal"], ["large", "Large"], ["larger", "Larger"]]} />
        <Choice legend={t("Motion")} name="motion" value={motion} onChange={(v) => keepSetting("motion", v)}
          options={[["system", "As this computer"], ["less", "No motion"]]} />
      </div>
    </Card>
  );
}

const Keys = ({ rows }: { rows: [keys: ReactNode, does: string][] }) => (
  <dl className="pairs keys">
    {rows.map(([keys, does]) => <div className="pair" key={does}><dt>{keys}</dt><dd>{t(does)}</dd></div>)}
  </dl>
);

export function SettingsView({ me }: { me: Me }) {
  const searches = me.role !== "super_admin" && me.role !== "auditor";
  return (
    <>
      <PageHead title={t("Settings")} />
      <div className="even">
        <Card title={t("Your account")}>
          <dl className="pairs">
            <dt>{t("Name")}</dt><dd>{me.name ?? "—"}</dd>
            <dt>{t("User ID")}</dt><dd className="mono">{me.user_id}</dd>
            <dt>{t("Role")}</dt><dd>{t(ROLE_NAMES[me.role])}</dd>
            {me.acting && <><dt>{t("Acting for")}</dt><dd>{me.acting.name}, {t(ROLE_NAMES[me.acting.role])}, {t("until the end of {day}", { day: lastDay(me.acting.until) })}</dd></>}
            {me.account_changed_at && <><dt>{t("Last change")}</dt><dd>{formatDateTime(me.account_changed_at)}</dd></>}
          </dl>
          <Note>{t("Your name, role and certificate are changed only by two other officers. Ask your Super Admin.")}</Note>
        </Card>
        <Renewal userId={me.user_id} />
        <Appearance />
        <Card title={t("Keyboard")}>
          <Keys rows={[
            [<kbd>{KEYS}</kbd>, searches ? "Search cases, pages and help from anywhere" : "Search pages and help from anywhere"],
            ...(searches ? [[<kbd>/</kbd>, "Go to the search box on Find cases"] as [ReactNode, string]] : []),
            [<kbd>Tab</kbd>, "Go to the next field or button"],
            [<kbd>Esc</kbd>, "Close a picture, a list or the search"],
          ]} />
        </Card>
      </div>
    </>
  );
}

export const SettingsPage: Screen = ({ me }) => <SettingsView me={me} />;
