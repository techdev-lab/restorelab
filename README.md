# RestoreLab

**Recovery drills for PostgreSQL backups stored in Restic.**

[![CI](https://github.com/techdev-lab/restorelab/actions/workflows/test.yml/badge.svg)](https://github.com/techdev-lab/restorelab/actions/workflows/test.yml)
[![Latest release](https://img.shields.io/github/v/release/techdev-lab/restorelab)](https://github.com/techdev-lab/restorelab/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/techdev-lab/restorelab)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A successful backup job does not show that the dump can be restored.
RestoreLab restores a PostgreSQL custom-format dump from a Restic
repository into a disposable Docker container, runs the SQL checks
you define, and writes a report of what was and was not tested.
It verifies backups; it does not create them.

## Demo

![RestoreLab terminal demo](docs/demo.gif)

## Quick start

**Requirements**

- Docker Engine 26.0.0 or later, 25.0.5+ on 25.x, or 23.0.11+ on 23.x
  (fixes for CVE-2024-29018; 24.x is rejected)
- Restic in `PATH` (0.17.0 or later for snapshot size metadata)
- Go 1.26 or later to install or build
  (see [build requirements](docs/BUILD_REQUIREMENTS.md))
- A Restic snapshot that contains a `pg_dump -Fc` file

**Install the latest release**

```bash
go install github.com/techdev-lab/restorelab/cmd/restorelab@latest
```

**Or build `main`** (includes unreleased features; the example contract is also in the v0.1.1 tag)

```bash
git clone https://github.com/techdev-lab/restorelab
cd restorelab
go build -o restorelab ./cmd/restorelab
```

**Run a drill**

Edit [examples/postgres-restic.yaml](examples/postgres-restic.yaml):
set `source.path` to the dump's path inside the snapshot, and
`test.image` to an image that matches your PostgreSQL major version and
extensions. The image must be pinned by digest and present locally;
RestoreLab does not pull it.

```bash
# the image named in the unedited example
docker pull postgres:16@sha256:f1c3376c26f2609ab9f29f71f824103fe2fcd8ee0346485cb6122a4f93df6f94

export RESTIC_REPOSITORY=/path/to/restic-repo
export RESTIC_PASSWORD_FILE=/path/to/password-file
export TEST_DB_PASSWORD=a-throwaway-password   # never a production password

# checks the contract and the environment; restores nothing
./restorelab validate examples/postgres-restic.yaml

./restorelab run examples/postgres-restic.yaml \
  --json=report.json --html=report.html
```

If you installed with `go install`, use `restorelab` instead of
`./restorelab` and supply your own copy of the contract.

### SQL checks

```yaml
checks:
  - name: asset_row_count
    type: sql
    query: "SELECT count(*) FROM asset"
    expect: { greater_than: 100000 }

  # less_than and on_fail: unreleased, main only
  - name: orphaned_files_bound
    type: sql
    query: "SELECT count(*) FROM file WHERE asset_id IS NULL"
    expect: { less_than: 10 }
    on_fail: warn
```

This fragment goes under `test:` in a contract; table names and
thresholds are placeholders. Each check runs your query with `psql` in
the disposable sandbox. Define exactly one expectation per check:

| Field          | Passes when                                  | Availability          |
|----------------|----------------------------------------------|-----------------------|
| `value`        | the output equals the value, as text         | v0.1.1                |
| `greater_than` | the integer output is strictly greater       | v0.1.1                |
| `less_than`    | the integer output is strictly less          | unreleased, main only |
| `min_length`   | the output is at least N bytes long          | unreleased, main only |

`on_fail: warn` (unreleased, main only) turns a mismatch into a
WARNING. A check that could not be executed is still a FAIL.

> **v0.1.1 ignores `on_fail` without any message**, so a check marked
> `warn` fails the drill there. See the [changelog](CHANGELOG.md).

### Exit codes

| Code | Meaning                                                  |
|------|----------------------------------------------------------|
| `0`  | success (a drill result of PASS or WARNING)              |
| `1`  | failure (invalid contract, failed drill, runtime error)  |
| `2`  | usage error                                              |

## How it works

```mermaid
flowchart TD
    P["Preflight: Docker, Restic, variables, password file"] --> R[("Restic repository")]
    R -->|restore the dump to a temporary directory| S["Check artifact size"]
    S --> L["pg_restore --list in a container with no network"]
    L --> N["Create internal network, volume and PostgreSQL container"]
    N --> A["Start and audit container isolation"]
    A --> D["pg_restore"]
    D --> C["SQL checks"]
    C --> X["Remove temporary files and Docker resources"]
    X --> O["Summary, plus JSON / HTML reports if requested"]
```

A failing stage stops the drill, the remaining stages are reported as
`NOT_RUN`, and cleanup still runs.

## Safety model

The PostgreSQL container that receives your data has:

- all capabilities dropped, then `CHOWN`, `DAC_OVERRIDE`, `FOWNER`,
  `SETGID` and `SETUID` added back
- `no-new-privileges`, no privileged mode, a read-only root filesystem
- one internal Docker network and no published ports
- no Docker socket mount
- the restored dump mounted read-only
- memory, PID and shared memory limits from the contract
- `limits.timeout` bounds the run; each SQL check is capped at 30 s.

RestoreLab inspects the running container and fails the drill if the
audited settings do not match. Contracts name environment variables
instead of holding secrets, and the drill does not connect to your
production database.

Cleanup is deferred, so it runs after success, failure, `Ctrl+C` or
`SIGTERM`. It cannot run if the process is killed or the host stops.

This is not a guarantee against a hostile dump or a compromised Docker
host. Read the threat model in [SECURITY.md](SECURITY.md).

## Honest limits

**Scope of the latest release, v0.1.1:** Restic, PostgreSQL
custom-format dumps, Docker Engine, and a CLI with JSON and HTML
reports. Features marked "unreleased, main only" above are not in it,
and neither are per-check durations in reports.

A passing drill does **not** show that:

- your application starts
- production permissions are correct
- a VM or Proxmox guest can be recovered
- the dump works on a different PostgreSQL version
- every row matches the source; only your checks are verified

Also note:

- `isolation.block_external_network`, `isolation.inspect_only`,
  `cleanup.remove_volumes` and `cleanup.force_remove` have no effect.
  The network is always internal and removal is always forced.
- Unknown YAML keys are silently ignored, so check spelling.
- `limits.max_artifact_size` is checked after the dump has been
  restored to the host's temporary directory. It does not protect that
  disk from filling.
- The resource limits apply to the PostgreSQL container, not to Restic
  on the host or to the `pg_restore --list` container.
- A cleanup failure is shown as a warning and does not change the exit
  code. A report write failure is printed to stderr and does not change
  it either.
- Reports contain check results and local paths. Review them before
  sharing.

Findings from earlier test runs are in
[real-world validation](docs/REAL-WORLD-VALIDATION.md).

## Roadmap

Planned work, without commitment, is in [ROADMAP.md](ROADMAP.md).

## Contributing and license

See [CONTRIBUTING.md](CONTRIBUTING.md). Released under the
[MIT license](LICENSE).

## AI assistance

This project was built with the help of AI tools. The maintainer is responsible for the code and releases.
