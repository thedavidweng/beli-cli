# Security Policy

## Session Storage

- `beli` stores only Beli JWT tokens (`access_token` and `refresh_token`) in your OS user config directory (`~/Library/Application Support/beli/session.json` on macOS, `~/.config/beli/session.json` on Linux).
- Your Beli password is never written to disk.
- The parent directory is created with mode `0700` and `session.json` is written atomically with mode `0600`.
- Bitwarden CLI sessions passed via `--bw-session` are forwarded through process environment (`BW_SESSION`), not command-line arguments.

## Safety Gates

- `--read-only` or `BELI_READONLY=1` blocks every remote write before any network call is sent (exit code `4`).
- `--dry-run` prints a deterministic `planned_mutations` preview with zero network writes.
- Every remote mutation or destructive operation requires explicit `--confirm` (exit code `10` if omitted).

## Mutation Audit Log

- Executed remote writes append a JSON line to `audit.jsonl` (mode `0600`) recording timestamp, request ID, command, action, target ID, and status.
- Credentials and tokens are never logged.

## Reporting Issues

Do not post real tokens, credentials, or personal account exports in public issues or pull requests.
