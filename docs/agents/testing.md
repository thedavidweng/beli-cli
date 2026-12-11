# Testing Rules

- Test real contracts with `net/http/httptest` rather than mocking internal helpers.
- Cover query parameter order, token refresh, pagination, empty-200 write bodies, UTF-8 filename safety, and safety gate exit codes (`4`, `10`, `0`).
- Never hardcode personal credentials, tokens, user UUIDs, or real account exports in test fixtures.
