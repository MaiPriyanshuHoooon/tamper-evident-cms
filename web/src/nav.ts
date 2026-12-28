// Menus by role (ui-spec §1, mockups) and which pages each role may open. An entry is added when its page is built;
// ui-spec says which entries of the mockups have none. The
// server enforces access (FR-AUTH-03); this only keeps the screens honest.
import { t } from "./text";
import type { Role } from "./api";
import type { IconName } from "./icons";

export type PageId =
  | "dashboard" | "new-case" | "my-cases" | "collect" | "court-packages" | "custody"
  | "incoming" | "priority" | "final-review" | "analyst-items" | "user-changes" | "alerts" | "figures"
  | "assign" | "technical-review" | "team"
  | "examinations" | "reports"
  | "checks" | "ledger" | "incident" | "maintenance" | "time-comparison" | "audit-log" | "verify" | "audit-reports"
  | "users" | "roles" | "health" | "backups" | "activity"
  | "receipt" | "receive" | "return" | "cosign" | "case-items" | "revocation-lists" | "acting" | "help" | "settings" | "search";

export interface MenuEntry {
  page: PageId;
  label: string;
  icon: IconName;
}
export type MenuRow = MenuEntry | { section: string };

const e = (page: PageId, label: string, icon: IconName): MenuEntry => ({ page, label, icon });
const custody = [{ section: "Records" }, e("search", "Find cases", "search"), e("custody", "Custody history", "timeline")];

export const MENUS: Record<Role, MenuRow[]> = {
  io: [
    e("dashboard", "Dashboard", "dashboard"), e("new-case", "New case", "newCase"), e("my-cases", "My cases", "folders"),
    e("collect", "Items to collect", "package"),
    e("court-packages", "Court packages", "certificate"),
    ...custody,
  ],
  lab_manager: [
    e("dashboard", "Dashboard", "dashboard"), e("incoming", "Incoming cases", "inbox"), e("priority", "Priority queue", "flag"),
    e("final-review", "Final review", "checklist"), e("court-packages", "Court packages", "certificate"),
    e("analyst-items", "Analysts' open items", "users"), e("figures", "Figures", "report"), e("user-changes", "User changes", "userCheck"),
    e("acting", "Acting officers", "id"), e("alerts", "Alerts", "warning"),
    e("revocation-lists", "Cancelled certificates", "ban"),
    ...custody,
  ],
  team_lead: [
    e("dashboard", "Dashboard", "dashboard"), e("assign", "Assign analyst", "userPlus"),
    e("technical-review", "Technical review", "checklist"), e("team", "Team", "users"), ...custody,
  ],
  analyst: [
    e("dashboard", "My queue", "dashboard"), e("examinations", "Examinations", "microscope"), e("reports", "Reports", "report"), ...custody,
  ],
  auditor: [
    e("checks", "Integrity checks", "shield"), e("ledger", "Hash-chained ledger", "link"), e("alerts", "Alerts", "warning"),
    e("verify", "Verify a case", "eye"),
    e("audit-reports", "Audit reports", "report"),
    e("maintenance", "Maintenance", "server"), e("time-comparison", "Time comparison", "clock"), e("audit-log", "Audit log", "checklist"),
    e("acting", "Acting officers", "id"),
  ],
  super_admin: [
    e("users", "Users", "users"), e("roles", "Roles", "id"), e("health", "System health", "server"), e("backups", "Backups", "database"), e("acting", "Acting officers", "userCheck"),
    e("revocation-lists", "Cancelled certificates", "ban"),
    { section: "Account" }, e("activity", "My activity", "history"),
  ],
};

export const ROLE_NAMES: Record<Role, string> = {
  io: "Investigating Officer",
  lab_manager: "Lab Manager",
  team_lead: "Team Lead",
  analyst: "Analyst",
  auditor: "Auditor",
  super_admin: "Super Admin",
};

/**
 * The case pages an acting officer gets besides the own ones, by the role acted in (FR-AUTH-06). Not the oversight
 * and administration pages of a Lab Manager. The pages of cases and items are where its other case duties are.
 */
const ACTING: Partial<Record<Role, MenuEntry[]>> = {
  lab_manager: [
    e("incoming", "Incoming cases", "inbox"), e("priority", "Priority queue", "flag"), e("final-review", "Final review", "checklist"),
    e("case-items", "Cases and items", "folders"),
  ],
  team_lead: [e("assign", "Assign analyst", "userPlus"), e("technical-review", "Technical review", "checklist"), e("team", "Team", "users")],
};

/** Every officer has Help, shown below the own menu. */
export const HELP: MenuEntry = e("help", "Help", "help");
export const SETTINGS: MenuEntry = e("settings", "Settings", "settings");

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
  return: { role: "io", menu: "collect" },
  "case-items": { role: "lab_manager", menu: "priority" },
  incident: { role: "auditor", menu: "alerts" },
};

export function canOpen(role: Role, page: PageId, acted?: Role): boolean {
  if (page === "help" || page === "settings") return true;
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

let moves = 0;
/** Told by the frame at every change of page. */
export const notePageChange = () => void moves++;
/** Whether this tab was on another page of the system before, so that the browser can go back to it. */
export const wasElsewhere = () => moves > 0;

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
