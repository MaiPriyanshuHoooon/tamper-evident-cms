# Tamper-Evident Case Management System

A case management system for digital evidence. It records every step of evidence handling, from case registration to report release. Each step is signed by the officer with a DSC and saved in a hash-chained ledger, and an independent Auditor server raises a live alert on outside changes and checks the ledger every hour.

> **Name change (2026-12-15):** earlier called "Blockchain Integrated Case Management System". No blockchain is used: the system relies on long-established cryptography — SHA-256 hash pointers, Merkle trees, DSC digital signatures and an independent Auditor server.

**Intended use:** a police organisation's own forensic facility, for internal governance of evidence handling and chain of custody. It can also serve as proof in court that digital evidence processed at the facility was handled properly.

**Status:** built and tested with made-up cases on one computer. Not yet tried with real DSC tokens, on Windows or on the real servers. The run in pictures: [docs/09-mvp-run](docs/09-mvp-run/README.md). Progress by phase and module: [phases/README.md](phases/README.md). The latest work, decisions and open problems: [REVIEW.md](REVIEW.md).

## Where to start
To see the system running, follow [Try the demo](docs/07-product/try-the-demo.md).

| You are | Read |
|---|---|
| New to the project | [docs/00-project/vision-and-scope.md](docs/00-project/vision-and-scope.md), then [docs/02-architecture/architecture.md](docs/02-architecture/architecture.md) |
| An agent (Claude or other) | [CLAUDE.md](CLAUDE.md) first: rules, roles and the review gate |
| Reviewing requirements | [docs/01-requirements/SRS.md](docs/01-requirements/SRS.md) |
| Building a module | [docs/03-design/SDS.md](docs/03-design/SDS.md), [docs/03-design/data-flow.md](docs/03-design/data-flow.md), [docs/04-ui/ui-spec.md](docs/04-ui/ui-spec.md) |
| Learning the concepts | [learn/](learn/README.md) |

Full index: [docs/README.md](docs/README.md).

## Folder layout
```
CLAUDE.md                rules for Claude and every agent (AGENTS.md points here)
.claude/agents/          subagents: test-writer, executor (Sonnet); code-reviewer, security-auditor (Opus 5.6); reader (Haiku)
REVIEW.md                where the work stands, review queue, decisions, module reviews
phases/                  build checklist: one folder per phase, one file per module
docs/
  00-project/            vision and scope, glossary
  01-requirements/       SRS (what the system shall do)
  02-architecture/       pipeline architecture + adr/ (decision records)
  03-design/             SDS (how it works inside), data flow
  04-ui/                 UI specification + mockups/
  05-delivery/           MVP definition, build phases
  06-process/            workflow, agent rules, TDD, review and audit
  07-product/            technical specification, user guide (updated with every feature)
  08-reviews/            one review and audit record per module
  09-mvp-run/            the MVP run in pictures, and its results
  reference/             approved PDFs: pipeline architecture, hardware requirement
learn/                   one concept per file
walkthrough/             one file per feature: the algorithm and where it is in the code
server/                  Go module: cmd/cms-server, cmd/cms-auditor, internal/ packages
web/                     React + TypeScript app (Vite)
tools/                   documentation checks, test database script
Makefile                 make test, make build
```

## Build and test
Needs Go 1.26 or later, Node 22, PostgreSQL 16 (or Docker) `strace` (Linux; used by the network test), and a C compiler with the `softhsm2` and `opensc` packages (a software token for the signing program's tests).
- `make test` starts a throwaway test database (`tools/test-db.sh`) and runs every Go and web test. It exits non-zero if any test fails.
- `make demo` starts the system with made-up data on one computer; `make demo-stop` removes it.
- `make build` builds the Go programs and the web app.
- `make test-db-stop` stops the test database.
