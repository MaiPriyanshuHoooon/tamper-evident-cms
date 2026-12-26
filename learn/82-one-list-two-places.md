# One list in two places (FR-DASH-01)

## The problem
A list is on the dashboard, and officers also want it on a page of its own. A copy is quick to make. Later one copy is changed and the other is not. The two places then show different things.

## The rule
- **One query** reads the list. Both places ask it.
- **One component** draws the list. Both places use it.
- A test draws both and compares the rows.

## In this project
`web/src/dashboards.tsx`: `CasesCard`, `AnalystsCard`, `CollectCard`. Test: `web/src/listpages.test.tsx`.
