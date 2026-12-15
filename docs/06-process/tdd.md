# Test-driven development

Every feature is built **red → green → refactor**, one vertical slice at a time (the `tdd` skill).

1. **Red:** the test-writer writes tests from the SRS IDs and runs them. They must fail because the behaviour is missing.
2. **Green:** the executor writes the smallest code that passes. Test files are not touched.
3. **Refactor:** tidy the code with the tests staying green.
4. **Record:** add the feature to `REVIEW.md` for the user to review later (CLAUDE.md §3).

## What to test
| Layer | How |
|---|---|
| Hashing, canonical JSON, ledger, Merkle | Unit tests with **fixed vectors**: RFC 6962 vectors, plus vectors computed independently (e.g. `sha256sum`) and cited in the test |
| Workflow | Table tests over every (state, role, action), covering allowed and refused |
| Database rules | Integration tests on a real PostgreSQL (Docker): add-only grants, transaction rollback |
| Tamper cases | Edit a block, a file and a signature directly, then expect detection and pinpointing |
| API | HTTP tests for every endpoint × every role (deny by default) |
| UI | Component tests for each screen state; the user reviews screens against the mockups |
| Properties | Merkle: every inclusion proof verifies; random edits are always found |

## Rules
- Test names carry the requirement ID: `TestMerkle_InclusionProof_FR_MRK_02`.
- One command runs everything: `make test`.
- A bug fix starts with a test that reproduces it (`diagnosing-bugs`).
- Coverage is not a target; every SRS requirement having a test is.
