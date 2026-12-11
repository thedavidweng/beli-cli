# beli-cli

Go/Cobra CLI (`beli`) for exporting your own Beli rankings, review notes, and photos, and assisting migration to Google Maps.

- Run `mise run gate` before every push (`hk.pkl` enforces this on `pre-push`).
- Keep this single root `AGENTS.md`; never add `CLAUDE.md`, `GEMINI.md`, `.cursorrules`, `.windsurfrules`, or `.clinerules`.
- Standards baseline: `thedavidweng/home` (`docs/standards.md`).
- Public record: never commit credentials, session tokens, personal exports, or machine-specific paths; see [GLOSSARY.md](GLOSSARY.md) for domain terms.
- Skills (reference only; install project-level via `npx skills add <pkg> -a codex`): `mattpocock/skills` (engineering/review), `emilkowalski/skills` (design/UI/motion), `thedavidweng/skills` (maintenance).
