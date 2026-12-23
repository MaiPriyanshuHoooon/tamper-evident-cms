// Menus by role (ui-spec §1, mockups) and which pages each role may open. The
// server enforces access (FR-AUTH-03); this only keeps the screens honest.
import type { Role } from "./api";
import type { IconName } from "./icons";

export type PageId =
  | "dashboard" | "new-case" | "my-cases" | "collect" | "court-packages" | "custody" | "help"
  | "incoming" | "priority" | "final-review" | "analyst-items" | "user-changes" | "alerts" | "figures"
  | "assign" | "technical-review" | "team"
  | "examinations" | "reports"
  | "checks" | "ledger" | "incident" | "audit-log" | "verify" | "audit-reports"
  | "users" | "roles" | "health" | "backups" | "activity"
  | "receive" | "return" | "cosign" | "case-items" | "revocation-lists";

export interface MenuEntry {
  page: PageId;
  label: string;
  icon: IconName;
}
export type MenuRow = MenuEntry | { section: string };

const e = (page: PageId, label: string, icon: IconName): MenuEntry => ({ page, label, icon });
const custody = [{ section: "Records" }, e("custody", "Custody history", "timeline")];

export const MENUS: Record<Role, MenuRow[]> = {
  io: [
    e("dashboard", "Dashboard", "dashboard"), e("new-case", "New case", "newCase"), e("my-cases", "My cases", "folders"),
    e("collect", "Items to collect", "package"), e("court-packages", "Court packages", "certificate"),
    ...custody, e("help", "Help", "help"),
  ],
  lab_manager: [
    e("dashboard", "Dashboard", "dashboard"), e("incoming", "Incoming cases", "inbox"), e("priority", "Priority queue", "flag"),
    e("final-review", "Final review", "checklist"), e("court-packages", "Court packages", "certificate"),
    e("analyst-items", "Analysts' open items", "users"), e("figures", "Figures", "report"), e("user-changes", "User changes", "userCheck"), e("alerts", "Alerts", "warning"),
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
    e("audit-log", "Audit log", "checklist"), e("verify", "Verify a case", "eye"), e("audit-reports", "Audit reports", "report"),
  ],
  super_admin: [
    e("users", "Users", "users"), e("roles", "Roles", "id"), e("health", "System health", "server"), e("backups", "Backups", "database"),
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

export const menuFor = (role: Role): MenuRow[] => MENUS[role] ?? [];
export const entries = (role: Role): MenuEntry[] => menuFor(role).filter((r): r is MenuEntry => "page" in r);
export const homePage = (role: Role): PageId => entries(role)[0]?.page ?? "help";

/** Pages reached from a screen rather than from the menu, and the menu entry they sit under. */
export const UNDER: Partial<Record<PageId, { role: Role; menu: PageId }>> = {
  receive: { role: "analyst", menu: "examinations" },
  return: { role: "io", menu: "collect" },
  "case-items": { role: "lab_manager", menu: "dashboard" },
  incident: { role: "auditor", menu: "alerts" },
};

export function canOpen(role: Role, page: PageId): boolean {
  // Every role that signs may be asked for a signature. The Super Admin confirms nothing (FR-ADM-04).
  if (page === "cosign") return role !== "super_admin";
  return entries(role).some((m) => m.page === page) || UNDER[page]?.role === role;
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
