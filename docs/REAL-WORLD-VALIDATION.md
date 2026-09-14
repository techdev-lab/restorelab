# Real-World Validation Notes

This document records findings from testing RestoreLab against
real production-like backups in a HomeLab environment, beyond
the synthetic fixtures used by scripts/test-e2e.sh.

Each finding includes:
- the observed failure
- the root cause (verified, not guessed)
- the fix
- the trade-off accepted

---

## 2026-09-14 - Photo-management app (PostgreSQL 14 + vector)

### Environment

- Database: PostgreSQL 14 with a vector-search extension
- Logical size: ~1.6 GB
- Dump: pg_dump -F c, ~500 MB
- Restic: fresh isolated repository, single snapshot

### Finding 1 - Image digest must come from production

Observed:
restore failed with: extension "vector" is not available.

Root cause:
the contract pointed at postgres:16 (the tool's example). The
production database runs PostgreSQL 14 with a custom extension,
so the stock image cannot load the dump.

Fix:
point the contract at the exact image digest used by the
production database, discovered by inspecting the running
container (docker inspect ... | grep RepoDigests).

Lesson:
never assume the stock postgres:N image. Real applications ship
custom images with extensions, and the restore target must match
the source's PostgreSQL major version and extension set.

---

### Finding 2 - Custom entrypoints may write to the rootfs

Observed:
after fixing the image, the sandbox container failed to start
with:
cp: cannot create regular file '/etc/postgresql/postgresql.conf':
Read-only file system.

Root cause (verified by reading the image's entrypoint script):
this particular image ships a custom docker-entrypoint.sh that
copies a config template into /etc/postgresql/postgresql.conf on
EVERY startup - a behaviour the stock PostgreSQL image does not
have.

RestoreLab's sandbox design mounts the root filesystem read-only
(ReadonlyRootfs: true) for security, which is incompatible with
that write pattern.

Fix:
add one small, memory-backed writable mount scoped only to
/etc/postgresql. In code:

    Tmpfs: map[string]string{
        "/tmp":            "size=256m,mode=1777",
        "/run/postgresql": "size=64m,mode=755",
        "/etc/postgresql": "size=8m,mode=0755",   // NEW
    },

Trade-off accepted:
- The rootfs stays read-only everywhere else.
- The new tmpfs is in memory only; nothing is written to disk.
- Its size is bounded to 8 MiB.
- It disappears when the container is removed.
- All other isolation guarantees (cap_drop ALL,
  no-new-privileges, no published ports, no Docker socket,
  single internal network) remain unchanged.

Lesson:
security policies that assume a "stock" image may collide with
real-world custom images. When they do, scope the relaxation to
the smallest possible path, prefer tmpfs over writable bind
mounts, and document the exact reason.

---

## Result after both fixes

- Full pipeline passed end to end
- Archive integrity check: PASS
- Isolated sandbox created
- 12/12 isolation properties verified
- Database started and accepted queries
- Data restored (structural verification)
- SQL checks passed
- Cleanup: PASS
- Zero impact on the live database at any point

---

## What is NOT proven by this run

- Application-level restore: only the database was restored.
  The full application (uploads, config, caches, etc.) was not
  started.
- Content-level correctness: checks verified that schemas exist
  and queries run, not that every row matches the source.
- Cross-version compatibility: the source and target PostgreSQL
  versions matched; cross-version restores are not covered.
- Long-running operations: this run completed in seconds.
  Multi-hour restores on much larger databases are untested.

These limitations are consistent with the Scope Notes emitted in
every RestoreLab report.
