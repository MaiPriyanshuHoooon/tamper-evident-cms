// Menus by role (ui-spec §1, mockups) and which pages each role may open. An entry is added when its page is built;
// ui-spec says which entries of the mockups have none. The
// server enforces access (FR-AUTH-03); this only keeps the screens honest.
import { m, t } from "./i18n";
import type { Role } from "./api";
import type { IconName } from "./icons";

export type PageId =
  | "dashboard" | "new-case" | "my-cases" | "collect" | "court-packages" | "custody"
  | "incoming" | "priority" | "final-review" | "analyst-items" | "user-changes" | "alerts" | "figures"
  | "assign" | "technical-review" | "team"
  | "examinations" | "reports"
  | "checks" | "ledger" | "incident" | "maintenance" | "time-comparison" | "audit-log" | "verify" | "audit-reports"
  | "users" | "roles" | "health" | "backups" | "activity"
  | "receipt" | "receive" | "return" | "cosign" | "case-items" | "revocation-lists" | "acting" | "help" | "search";

export interface MenuEntry {
  page: PageId;
  label: string;
  icon: IconName;
}
export type MenuRow = MenuEntry | { section: string };

const e = (page: PageId, label: string, icon: IconName): MenuEntry => ({ page, label, icon });
const custody = [{ section: m("Records") }, e("search", m("Find cases"), "search"), e("custody", m("Custody history"), "timeline")];

export const MENUS: Record<Role, MenuRow[]> = {
  io: [
    e("dashboard", m("Dashboard"), "dashboard"), e("new-case", m("New case"), "newCase"), e("my-cases", m("My cases"), "folders"),
    e("collect", m("Items to collect"), "package"),
    e("court-packages", m("Court packages"), "certificate"),
    ...custody,
  ],
  lab_manager: [
    e("dashboard", m("Dashboard"), "dashboard"), e("incoming", m("Incoming cases"), "inbox"), e("priority", m("Priority queue"), "flag"),
    e("final-review", m("Final review"), "checklist"), e("court-packages", m("Court packages"), "certificate"),
    e("analyst-items", m("Analysts' open items"), "users"), e("figures", m("Figures"), "report"), e("user-changes", m("User changes"), "userCheck"),
    e("acting", m("Acting officers"), "id"), e("alerts", m("Alerts"), "warning"),
    e("revocation-lists", m("Cancelled certificates"), "ban"),
    ...custody,
  ],
  team_lead: [
    e("dashboard", m("Dashboard"), "dashboard"), e("assign", m("Assign analyst"), "userPlus"),
    e("technical-review", m("Technical review"), "checklist"), e("team", m("Team"), "users"), ...custody,
  ],
  analyst: [
    e("dashboard", m("My queue"), "dashboard"), e("examinations", m("Examinations"), "microscope"), e("reports", m("Reports"), "report"), ...custody,
  ],
  auditor: [
    e("checks", m("Integrity checks"), "shield"), e("ledger", m("Hash-chained ledger"), "link"), e("alerts", m("Alerts"), "warning"),
    e("verify", m("Verify a case"), "eye"),
    e("audit-reports", m("Audit reports"), "report"),
    e("maintenance", m("Maintenance"), "server"), e("time-comparison", m("Time comparison"), "clock"), e("audit-log", m("Audit log"), "checklist"),
    e("acting", m("Acting officers"), "id"),
  ],
  super_admin: [
    e("users", m("Users"), "users"), e("roles", m("Roles"), "id"), e("health", m("System health"), "server"), e("backups", m("Backups"), "database"), e("acting", m("Acting officers"), "userCheck"),
    e("revocation-lists", m("Cancelled certificates"), "ban"),
    { section: m("Account") }, e("activity", m("My activity"), "history"),
  ],
};

export const ROLE_NAMES: Record<Role, string> = {
  io: m("Investigating Officer"),
  lab_manager: m("Lab Manager"),
  team_lead: m("Team Lead"),
  analyst: m("Analyst"),
  auditor: m("Auditor"),
  super_admin: m("Super Admin"),
};

/**
 * The case pages an acting officer gets besides the own ones, by the role acted in (FR-AUTH-06). Not the oversight
 * and administration pages of a Lab Manager. The pages of cases and items are where its other case duties are.
 */
const ACTING: Partial<Record<Role, MenuEntry[]>> = {
  lab_manager: [
    e("incoming", m("Incoming cases"), "inbox"), e("priority", m("Priority queue"), "flag"), e("final-review", m("Final review"), "checklist"),
    e("case-items", m("Cases and items"), "folders"),
  ],
  team_lead: [e("assign", m("Assign analyst"), "userPlus"), e("technical-review", m("Technical review"), "checklist"), e("team", m("Team"), "users")],
};

/** Every officer has Help, shown below the own menu. */
export const HELP: MenuEntry = e("help", m("Help"), "help");

/** `acted` is the role the officer acts in now, if any. */
export function menuFor(role: Role, acted?: Role): MenuRow[] {
  const own = MENUS[role] ?? [];
  const more = (acted && ACTING[acted]) || [];
  return more.length ? [...own, { section: t("Acting as {role}", { role: t(ROLE_NAMES[acted!]) }) }, ...more] : own;
}
export const entries = (role: Role, acted?: Role): MenuEntry[] => menuFor(role, acted).filter((r): r is MenuEntry => "page" in r);
export const homePage = (role: Role): PageId => entries(role)[0]?.page ?? "dashboard";

/** Pages reached from a screen rather than from the menu, and the menu entry they sit under. */
export const UNDER: Partial<Record<PageId, { role: Role; menu: PageId }>> = {
  receive: { role: "analyst", menu: "examinations" },
  return: { role: "io", menu: "dashboard" },
  "case-items": { role: "lab_manager", menu: "dashboard" },
  incident: { role: "auditor", menu: "alerts" },
};

export function canOpen(role: Role, page: PageId, acted?: Role): boolean {
  if (page === "help") return true;
  // Every role that signs may be asked for a signature. The Super Admin confirms nothing (FR-ADM-04).
  if (page === "cosign") return role !== "super_admin";
  // A receipt is printed from the custody history, so by whoever has that page (F4.22).
  const own = page === "receipt" ? "custody" : page;
  return entries(role, acted).some((m) => m.page === own) || UNDER[page]?.role === role;
}

export interface Location {
  page: PageId | "";
  ref: string;
}

/** `#/custody/318%2F2026` is page `custody`, case `318/2026`. */
export function parseHash(hash: string): Location {
  const [page = "", ref = ""] = hash.replace(/^#\/?/, "").split("/");
  let decoded = "";
  try {
    decoded = decodeURIComponent(ref);
  } catch {
    decoded = ref;
  }
  return { page: page as PageId | "", ref: decoded };
}

export const href = (page: PageId, ref?: string) => `#/${page}${ref ? `/${encodeURIComponent(ref)}` : ""}`;
