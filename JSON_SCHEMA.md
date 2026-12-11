# JSON Output Schema

All `beli` commands support `--json` (and optional `--pretty`) for deterministic machine and AI-agent consumption.

## Success Envelope

```json
{
  "ok": true,
  "data": {},
  "meta": {
    "command": "rankings.list",
    "duration_ms": 142,
    "schema_version": "2026-12-11",
    "request_id": "a1b2c3d4e5f60708"
  }
}
```

- `ok`: `true` on success.
- `data`: Command-specific object or array.
- `meta.command`: Dot-delimited command identifier (for example `bookmarks.add`, `profile.stats`).
- `meta.duration_ms`: Elapsed wall-clock time in milliseconds.
- `meta.schema_version`: Envelope contract version.
- `meta.request_id`: Per-invocation random hex correlation ID (also written to `audit.jsonl` for mutations).

## Error Envelope

```json
{
  "ok": false,
  "error": {
    "code": "CONFIRMATION_REQUIRED",
    "message": "this mutation operation requires --confirm to execute (or pass --dry-run to preview)",
    "category": "safety",
    "retryable": false
  },
  "meta": {
    "command": "bookmarks.add",
    "duration_ms": 1,
    "schema_version": "2026-12-11",
    "request_id": "9f8e7d6c5b4a3210"
  }
}
```

## Error Codes and Exit Codes

| Exit Code | Error Code | Category | Meaning |
| --- | --- | --- | --- |
| `0` | none | none | Command succeeded |
| `1` | `UNKNOWN` | `internal` | Unexpected runtime error |
| `2` | `INVALID_ARGUMENTS` | `validation` | Missing or malformed flags or arguments |
| `3` | `AUTH_REQUIRED`, `AUTH_SESSION_EXPIRED` | `auth` | No local session or JWT rejected (HTTP 401) |
| `4` | `READ_ONLY_VIOLATION` | `safety` | Remote write blocked by `--read-only` or `BELI_READONLY=1` |
| `5` | `RATE_LIMITED`, `NETWORK_ERROR` | `network` | HTTP 429 throttle or network failure |
| `6` | `API_ERROR` | `api` | Upstream Beli API returned non-2xx status |
| `7` | `VALIDATION_FAILED` | `validation` | Semantic input validation failure |
| `10` | `CONFIRMATION_REQUIRED` | `safety` | Remote write attempted without `--confirm` |

## Mutation Dry-Run Plan

When `--dry-run` is passed to any mutating command, `data` contains:

```json
{
  "dry_run": true,
  "planned_mutations": [
    {
      "action": "add_bookmark",
      "target": "255504",
      "payload": {
        "user_id": "...",
        "business_id": 255504,
        "category": "RES"
      }
    }
  ]
}
```

## Export Dataset (`export.json`)

`beli export` writes `export.json` containing:

- `exported_at`: RFC3339 UTC timestamp
- `user`: `{ id, username, full_name, home_city }`
- `summary`: `{ total_places, places_with_notes, places_with_photos, total_photos, downloaded_photos, skipped_photos, failed_photos, total_bookmarks, categories }`
- `places[]`: each entry includes `business_id`, `place_id` (Google Maps Place ID), `name`, `category`, `city`, `neighborhood`, `country`, `lat`, `lng`, `cuisines`, `score`, `labels`, `visit_dates`, `latest_visit_date`, `notes`, `photo_dir`, `photos[]`, `google_maps_url`, `google_maps_write_review_url`, `suggested_stars`, and `suggested_review_text`
- `bookmarks[]` (optional when `--include-bookmarks` is set)
