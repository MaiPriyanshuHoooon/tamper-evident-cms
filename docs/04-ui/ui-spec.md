# UI specification (finalised)

Finalised on 2026-12-09 from the approved mockups in [mockups/](mockups/), which are also shown in `../reference/CMS-Pipeline-Architecture.pdf`. The layout is a government portal (navy top bar), and the finish is a clean white, Apple-like design. Build screens to match the mockups; where a mockup and this text differ, this text wins.

## 1. Layout
- **Top bar:** 58 px high, navy `#0f2a4a`.
  - Left: an emblem (a circle with a gold `#c9a227` ring) and "Blockchain Integrated Case Management System", with the subtitle "Digital evidence and chain of custody".
  - Right: alerts bell with count, help, then user initials, name and role.
- **Left menu:** white, 228 px wide, items differ by role (§3). Active item: background `rgba(15,42,74,.07)`, navy text, semibold. Counts are right-aligned, in a red pill only for alerts.
- **Page:** background `#f5f5f7`. Breadcrumb (12.5 px, grey), then the page title (26 px, semibold) with actions on the right.
- **Cards:** white, 1 px border `rgba(0,0,0,.07)`, radius 12, very light shadow. Card header: title 15 px semibold, note 12.5 px grey on the right.

## 2. Tokens
| Token | Value |
|---|---|
| Font | `-apple-system, "SF Pro Text", system-ui, sans-serif`; mono `"SF Mono", ui-monospace, Menlo` for codes, times, IDs |
| Text | `#1d1d1f` main, `#6e6e73` secondary, `#86868b` tertiary |
| Primary button | navy `#0f2a4a`, white text, radius 8 |
| Secondary button | white, border `rgba(0,0,0,.14)` |
| Danger / alert | red `#c4281c`: **only** for refused, mismatch, on hold and alert counts |
| Icons | Tabler icons, outline, 16–18 px |
| Inputs | `#fbfbfd` background, radius 8, 40 px min height |

## 3. Status style (decided)
Plain text with a small grey icon. No coloured pills.
- **Neutral states** (grey icon, normal text):
  - ✓ Completed / Matches / Released
  - ◌ In progress / Examination
  - 🕒 Awaiting
  - 👁 Review
- **Problem states** (red icon, bold text): ⊘ Refused, ⚠ Mismatch, ⏸ On hold.
- **Alert rows:** a thin red left edge (3 px inset).
- **Alert banners:** white card with a 4 px red left border and an icon. Title on the first line, plain explanation on the second.

## 4. Screens
| Screen | Role | Mockup | Must show |
|---|---|---|---|
| Sign in | All | `login.png` | User ID, password, OTP, DSC token status, "every sign-in is recorded" |
| Dashboard | IO | `io-dash.png` | 4 counts, my cases with status, reports ready |
| Case details (step 1 of 3) | IO | `intake-a.png` | Stepper, case form, documents with fingerprints, "before you continue" |
| Evidence items (step 2 of 3) | IO | `intake-b.png` | 8 type tiles, items table, item form |
| Dashboard | Lab Manager | `labmanager.png` | Integrity alert banner, 4 counts, cases by priority, analyst workload |
| Assign analyst | Team Lead | `tl-dash.png` | Analysts with open cases and experience, case summary, "Sign with DSC and assign" |
| My queue | Analyst | `an-dash.png` | Cases by priority, next-step checklist |
| Custody timeline | Lab Manager, IO | `case-timeline.png` | Each step, officer, DSC signed, where saved, block number; evidence storage; blockchain check |
| Integrity checks | Auditor | `checks.png` | Last/next check, hourly results with mismatches marked |
| Blockchain ledger | Auditor | `ledger.png` | Latest blocks with previous code and block code; Auditor copy status |
| Ledger mismatch alert | Auditor | `alert.png` | Blocks checked with the changed block pinpointed, alert details, linked activity |
| Audit log | Auditor | `audit-log.png`, `audit-db.png` | Filters, events with result, event details, read-only note |
| Case (view only) | Super Admin | `superadmin.png` | "Action not permitted" banner, permissions list |
| My activity | Super Admin | `sa-log.png` | "Not available to admin accounts" |

The **review screens** (Team Lead technical review, Lab Manager acceptance and final review) and the **court package** screen have no mockup yet. They are designed in their build phase, in the same style, and approved by the user before being built.

## 5. Writing rules for screen text
- Plain official English and sentence case.
- Say what happened and what to do next.
- Show times as `09 Dec 2026 11:47:12` in IST.
- Show hashes shortened as `a3f9…02be`; the full value appears on hover or copy.
- Never use "tamper-proof".
