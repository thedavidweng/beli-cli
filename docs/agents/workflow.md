# Workflow Rules

- Sync before starting (`git pull --ff-only`) and commit in small Conventional-Commit slices.
- Run `mise run gate` before every push.
- Never add agent co-author trailers or agent names to commits or branch names.
- Never commit `exports/`, `session.json`, `audit.jsonl`, or machine-specific user paths.
