# Changelog

## Unreleased

### Added

- SQL check expectations `less_than` and `min_length`.
- `on_fail: warn` downgrades a check that ran and did not match to a
  WARNING. A check that was not executed is still a FAIL.
- `limits.timeout` bounds the whole drill.
- Per-check durations in JSON and HTML reports (report schema 1.1).

## 0.1.1

v0.1.0 could report PASS when a SQL check never ran. Re-run any drill
whose PASS you relied on with v0.1.1. In old JSON/HTML reports, any
check marked NOT_RUN or SKIPPED means that PASS is not valid.

### Fixed

- A SQL check that times out or cannot be executed is now a FAIL,
  with the error and failure reason recorded.
- A report with an unexecuted check, or with no executed check, is
  now a FAIL (exit code 1). Unsupported check types are a FAIL.
- The Docker Engine 25.x minimum for CVE-2024-29018 is 25.0.5.
- README corrections: Go and Docker requirements, clone URL, and
  contract fields that have no effect.

### Retracted

- v0.1.0 is retracted.
