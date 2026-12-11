# CLI Safety Rules

- Classify every command into `read`, `mutation`, or `destructive`.
- Route all non-read commands through `g.guardWrite()` so `--read-only` (`BELI_READONLY=1`), `--dry-run`, `--confirm`, and `audit.jsonl` apply uniformly.
- Never print passwords, Bitwarden session keys, or JWTs to stdout, stderr, or audit logs.
