# RestoreLab

![CI](https://github.com/techdev-lab/restorelab/actions/workflows/test.yml/badge.svg)
![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)
![Go Version](https://img.shields.io/badge/go-1.26+-00ADD8.svg)

> Recovery drill verification for PostgreSQL backups.

![RestoreLab demo](docs/demo.gif)

RestoreLab answers one question:

> Can I actually restore this archive right now, in isolation,
> without touching production?

It is not a backup tool. It is a verification layer on top of
Restic that restores a PostgreSQL archive inside a hardened,
disposable Docker container, runs your SQL checks against it,
and prints a report showing exactly what was and was not tested.

## Why this exists

A backup job reporting "success" only proves the job ran. It does not
prove the archive is restorable, and it does not prove the database
that comes out of it is structurally correct. The gap between "the
backup script exited 0" and "I can actually recover this service" is
where real incidents happen — and it usually only gets discovered
during an actual outage, when it's too late to do anything but
apologize.

RestoreLab closes that gap by giving you a way to prove restorability
on a schedule, in an isolated sandbox, without ever touching your
production database or host.

## How it works

```mermaid
flowchart LR
    A[("Restic\nrepository")] -->|restore snapshot| B["PostgreSQL\ncustom-format dump"]
    B --> C

    subgraph C["Hardened disposable Docker sandbox"]
        direction LR
        D["pg_restore"] --> E["SQL checks\n(your contract)"]
    end

    E --> F["JSON + HTML\nreport"]
    C -.->|always, via defer| G["Cleanup\n(container + volumes removed)"]

    style C fill:#0d1117,stroke:#58a6ff,color:#c9d1d9
    style G fill:#161b22,stroke:#8b949e,color:#8b949e
```

The sandbox has no published ports, no Docker socket mount, and never
touches your production database. See [Security properties](#security-properties)
for the full list of hardening measures.

## Why not just...

| Approach | Archive exists | Archive not corrupted | Database actually restores | Runs isolated from production |
|---|---|---|---|---|
| Backup job reported success | Yes | No | No | — |
| `restic check` | Yes | Yes | No | — |
| `pg_restore --list` | Yes | Yes | No | — |
| Manual restore drill by hand | Yes | Yes | Yes | Usually not (spare or prod-adjacent box) |
| **RestoreLab** | Yes | Yes | Yes | Yes — hardened, disposable container |

## Scope of v0.1.1

Supported: Restic repositories / PostgreSQL (custom-format dumps) / Docker Engine / CLI with JSON + HTML reports.

Not supported in v0.1.1: Borg, PBS, Duplicati / MySQL, MariaDB, SQLite / Kubernetes, Podman / Web UI, scheduler, alerts.

Anything not in the supported list is deliberately deferred to ROADMAP.md and will not enter v0.1.1.

## SQL checks in the contract

`less_than`, `min_length`, `on_fail`, the drill-wide timeout and
per-check durations are not in v0.1.1; build from source to use them.

Each check runs a read-only query against the restored sandbox
database and compares the result to an expectation. Exactly one
expectation field per check:

| Field          | Meaning                                              |
|----------------|------------------------------------------------------|
| `value`        | actual must equal the expected value (string compare) |
| `greater_than` | actual integer must be strictly greater              |
| `less_than`    | actual integer must be strictly less                 |
| `min_length`   | returned text must be at least N characters long     |

Optional `on_fail: warn` downgrades a failing check to a WARNING
instead of a hard FAIL — useful for advisory sanity bounds (e.g.
an approximate row count) that should not block an otherwise
successful recovery verification. It only applies to a check that ran
and did not match: a check that could not be executed is always a FAIL.

```yaml
checks:
  - name: asset_row_count
    type: sql
    query: "SELECT count(*) FROM asset"
    expect: { greater_than: 100000 }

  - name: orphaned_files_bound
    type: sql
    query: "SELECT count(*) FROM file WHERE asset_id IS NULL"
    expect: { less_than: 10 }
    on_fail: warn
```

The drill-wide `limits.timeout` bounds the whole restore +
validation sequence; every stage and every SQL check records its
duration in the JSON and HTML reports.

## Quick start

Install directly (requires Go 1.26+):

```bash
go install github.com/techdev-lab/restorelab/cmd/restorelab@latest
```

Or build from source:

```bash
git clone https://github.com/techdev-lab/restorelab
cd restorelab
go build -o restorelab ./cmd/restorelab
```

On Debian/Ubuntu, the Docker SDK requires CGO. See docs/BUILD_REQUIREMENTS.md.

Validate a contract:

```bash
export RESTIC_REPOSITORY=/path/to/restic-repo
export RESTIC_PASSWORD_FILE=/path/to/password-file
export TEST_DB_PASSWORD=your-sandbox-db-password

./restorelab validate examples/real-world/immich-real-test.yaml
```

Run a drill:

```bash
./restorelab run examples/real-world/immich-real-test.yaml \
  --json=report.json --html=report.html
```

## Prerequisites

- Docker Engine 26.0.0+, or a patched maintenance release: 25.0.5+
  on 25.x, 23.0.11+ on 23.x (fixes CVE-2024-29018; 24.x is rejected)
- Restic 0.14.0+ (0.17.0+ recommended for size metadata)
- Go 1.26+ if building from source
- PostgreSQL image pinned by digest

## Real-world validation

See docs/REAL-WORLD-VALIDATION.md for findings from running RestoreLab
against production backup archives, including a case where it surfaced
that a service's data directory contained no persistent database at
all — a gap that would only have been discovered during an actual
recovery attempt.

## Contract limitations

- These fields are accepted but have no effect:
  `isolation.block_external_network` (the network is always
  internal), `isolation.inspect_only`, `cleanup.remove_volumes`
  and `cleanup.force_remove` (removal is always forced).
- A cleanup failure is reported as a warning and does not change
  the exit code.
- A report write failure is printed to stderr and does not change
  the exit code.
- Unknown YAML keys are silently ignored, so check spelling.

## Security properties

- `cap_drop: ALL`
- `no-new-privileges`
- Read-only root filesystem
- No published ports
- No privileged mode
- No Docker socket mount
- Internal network only
- Artifact bind-mounted read-only
- Memory / PIDs / shm bounded
- Cleanup via `defer`, guaranteed on success, failure, or interrupt

See SECURITY.md for the full threat model.

## Exit codes

```
0  success (overall PASS or WARNING)
1  failure (contract invalid, drill failed, runtime error)
2  usage error
```

## Roadmap

- v0.2.0: MariaDB support
- v0.3.0: Borg provider
- v0.4.0: Proxmox Backup Server
- v1.0.0: Optional web UI, scheduling, alerts

See ROADMAP.md for details.

## Contributing

Issues and pull requests are welcome. See CONTRIBUTING.md for
guidelines.

## License

MIT. See LICENSE.
