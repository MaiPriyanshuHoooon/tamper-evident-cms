// What each page shows for a signed-in officer.
import { m, t } from "./i18n";
import type { Me } from "./api";
import { canOpen, entries, homePage, parseHash, UNDER, type Location, type PageId } from "./nav";
import { Banner, Card, Note, PageHead } from "./ui";

/** Pages that hold case records. Admin accounts never get them (FR-ADM, CLAUDE.md §6). */
const CASE_PAGES: ReadonlySet<PageId> = new Set([
  "new-case", "my-cases", "collect", "court-packages", "custody", "receipt", "incoming", "priority", "final-review",
  "analyst-items", "assign", "technical-review", "examinations", "reports", "receive", "return", "verify", "cosign", "case-items", "team", "incident", "figures", "search",
]);

export type Screen = (props: { me: Me; loc: Location }) => React.ReactNode;

export function Refused({ title, children }: { title: string; children: string }) {
  return (
    <>
      <PageHead trail={t("Home")} title={t("Not available")} />
      <Banner icon="ban" title={title}>{children}</Banner>
    </>
  );
}

export function NotBuilt({ title }: { title: string }) {
  return (
    <>
      <PageHead trail={t("Home")} title={title} />
      <Card title={title}>
        <Note>{t("This screen is not built yet.")}</Note>
      </Card>
    </>
  );
}

export function resolve(me: Me, hash: string, screens: Partial<Record<PageId, Screen>>): { active: PageId | ""; body: React.ReactNode } {
  const loc = parseHash(hash);
  const page = loc.page || homePage(me.role);
  if (!canOpen(me.role, page, me.acting?.role)) {
    const body =
      me.role === "super_admin" && CASE_PAGES.has(page)
        ? <Refused title={t("Case records are not available to admin accounts")}>{t("Your account manages users and servers. It cannot open a case.")}</Refused>
        : <Refused title={t("This page is not available to your role")}>{t("Choose a page from the menu.")}</Refused>;
    return { active: "", body };
  }
  const menu = entries(me.role, me.acting?.role);
  const listed = menu.some((entry) => entry.page === page);
  const active = page === "cosign" ? homePage(me.role) : listed ? page : page === "receipt" ? "custody" : UNDER[page]?.menu ?? page;
  const Screen = screens[page];
  const title = t(menu.find((entry) => entry.page === active)?.label ?? m("Page"));
  return { active, body: Screen ? <Screen key={hash} me={me} loc={{ ...loc, page }} /> : <NotBuilt title={title} /> };
}
