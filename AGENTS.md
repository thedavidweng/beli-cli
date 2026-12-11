# beli-cli

Go/Cobra CLI (`beli`) covering the full Beli mobile app API surface with standardized JSON envelopes, mutation safety gates, JSONL audit logs, local backups, and Google Maps migration helpers.

- Run `mise run gate` before every push (`hk.pkl` enforces this on `pre-push`).
- Keep this single root `AGENTS.md`; never add `CLAUDE.md`, `GEMINI.md`, `.cursorrules`, `.windsurfrules`, or `.clinerules`.
- Standards baseline: `thedavidweng/home` (`docs/standards.md`).
- Safety gates: every remote write honors `--read-only`, `--dry-run`, `--confirm`, and JSONL audit logging; see [GLOSSARY.md](GLOSSARY.md).
- Local guides: [engineering](docs/agents/engineering.md) · [testing](docs/agents/testing.md) · [workflow](docs/agents/workflow.md) · [CLI safety](docs/agents/cli-safety.md).
- Skills (reference only; install project-level via `npx skills add <pkg> -a codex`): `mattpocock/skills` (engineering/review), `emilkowalski/skills` (design/UI/motion), `thedavidweng/skills` (maintenance).
