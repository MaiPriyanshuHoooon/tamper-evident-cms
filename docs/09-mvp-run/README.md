# The MVP run in pictures

Made on 2026-12-26 with the finished programs and the demo: one computer, software tokens, made-up officers and cases. The pictures were taken by `tools/demo-walk.js`; all 14 steps passed.

## First pages of each role
| No. | Picture | What it shows |
|---|---|---|
| 1 | [01-io-dashboard.png](0-dashboards/01-io-dashboard.png) | Investigating Officer |
| 2 | [02-manager-dashboard.png](0-dashboards/02-manager-dashboard.png) | Lab Manager |
| 3 | [03-lead-dashboard.png](0-dashboards/03-lead-dashboard.png) | Team Lead |
| 4 | [04-analyst-queue.png](0-dashboards/04-analyst-queue.png) | Analyst |
| 5 | [05-admin-users.png](0-dashboards/05-admin-users.png) | Super Admin: users |
| 6 | [06-io-dashboard-hindi.png](0-dashboards/06-io-dashboard-hindi.png) | Investigating Officer, in Hindi |

## 1. One case, from registration to the return of the item
| No. | Picture | What it shows |
|---|---|---|
| 1 | [01-intake-case-details.png](1-case/01-intake-case-details.png) | The Investigating Officer registers the case |
| 2 | [02-intake-item.png](1-case/02-intake-item.png) | The evidence item is added |
| 3 | [03-intake-review-and-sign.png](1-case/03-intake-review-and-sign.png) | Check before signing |
| 4 | [04-intake-signed.png](1-case/04-intake-signed.png) | Signed and saved as a ledger block |
| 5 | [05-acceptance.png](1-case/05-acceptance.png) | The Lab Manager accepts the case and sets the priority |
| 6 | [06-assignment.png](1-case/06-assignment.png) | The Team Lead gives the item to an analyst |
| 7 | [07-receipt-of-item.png](1-case/07-receipt-of-item.png) | The analyst checks the seal and receives the item |
| 8 | [08-imaging.png](1-case/08-imaging.png) | The fingerprints of the image are compared |
| 9 | [09-imaging-signed.png](1-case/09-imaging-signed.png) | The imaging is signed |
| 10 | [10-report.png](1-case/10-report.png) | The examination report |
| 11 | [11-technical-review.png](1-case/11-technical-review.png) | Technical review by the Team Lead |
| 12 | [12-final-review.png](1-case/12-final-review.png) | Final review and release by the Lab Manager |
| 13 | [13-re-sealing.png](1-case/13-re-sealing.png) | The analyst re-seals the item |
| 14 | [14-return.png](1-case/14-return.png) | The Investigating Officer signs for the returned item; the case closes |
| 15 | [15-custody-history.png](1-case/15-custody-history.png) | Every step with its officer, signature and ledger block |
| 16 | [16-printed-receipts.png](1-case/16-printed-receipts.png) | The receipt for the returned item |
| 17 | [17-court-package.png](1-case/17-court-package.png) | The court package and the certificate |
| 18 | [18-custody-history-hindi.png](1-case/18-custody-history-hindi.png) | The custody history in Hindi |

## 2. The tampering test
A seal number was changed directly in the database, past the system. The Auditor server found it, raised an alert and put the case on hold. Another demo case (904/2026) had been changed in the same way before, so two cases are on hold.

| No. | Picture | What it shows |
|---|---|---|
| 1 | [01-auditor-integrity-checks.png](2-tampering/01-auditor-integrity-checks.png) | The Auditor's check finds the mismatch |
| 2 | [02-auditor-alerts.png](2-tampering/02-auditor-alerts.png) | The alert, and the case on hold |
| 3 | [03-auditor-alerts-hindi.png](2-tampering/03-auditor-alerts-hindi.png) | The same in Hindi |
| 4 | [04-manager-alerts-after-the-change.png](2-tampering/04-manager-alerts-after-the-change.png) | The Lab Manager sees the seal number before and after the change |
| 5 | [05-case-on-hold.png](2-tampering/05-case-on-hold.png) | The case can no longer be opened |
| 6 | [06-case-on-hold-hindi.png](2-tampering/06-case-on-hold-hindi.png) | The same in Hindi |
| 7 | [07-auditor-ledger.png](2-tampering/07-auditor-ledger.png) | The Auditor's own copy of the ledger |
| 8 | [08-auditor-audit-log.png](2-tampering/08-auditor-audit-log.png) | The Auditor's audit log |

## The written results
- [acceptance-run.txt](acceptance-run.txt): the full scenario with the real programs, without a browser. It has 3 items, both tampering tests, and what the pictures do not show: the record is put right from the Auditor's copy, both officers sign, and the hold ends. Every line passed.
- [load-test.txt](load-test.txt): 50 officers at once and 1,000 cases. The slowest page took 0.17 seconds.

**Not shown here:** real DSC tokens, a Windows computer and the real servers were not tried.
