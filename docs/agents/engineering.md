# Go Coding Rules

- Follow existing Cobra command, `g.emit()`, and `g.guardWrite()` patterns; avoid speculative wrappers or dead fallbacks.
- Synchronize command/flag changes with `COMMANDS.md` and `JSON_SCHEMA.md` in the same commit.
- Respect Beli API invariants discovered in live testing:
  - Always send `Origin` and a browser-like `User-Agent` header (missing headers trigger HTTP 403).
  - Preserve query parameter order on `/api/get-ranking/` and `/api/get-bookmark/` (`user` before `category`; alphabetical ordering returns HTTP 405).
  - Include guide feature-flag query parameters on `/api/user-guide/` endpoints (omitting them returns empty lists).
  - Accept empty HTTP 200 bodies on write endpoints such as `/api/add-bookmark/`.
- Keep non-test comment lines under 5% of non-blank lines (enforced by `mise run conventions`).
