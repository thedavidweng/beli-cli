<p align="center">
  <img src="assets/icon.png" alt="Beli CLI Logo" width="400">
</p>

<h1 align="center">beli-cli</h1>

<p align="center">
  Local, agent-friendly command-line tool for <a href="https://beliapp.com">Beli</a>.
</p>

<p align="center">
  <a href="https://github.com/thedavidweng/beli-cli/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/thedavidweng/beli-cli/ci.yml?branch=main&style=flat-square&label=ci" alt="CI"></a>
  <a href="https://github.com/thedavidweng/beli-cli/releases"><img src="https://img.shields.io/github/v/release/thedavidweng/beli-cli?style=flat-square" alt="Release"></a>
  <a href="https://github.com/thedavidweng/beli-cli/blob/main/LICENSE"><img src="https://img.shields.io/github/license/thedavidweng/beli-cli?style=flat-square" alt="License"></a>
  <img src="https://img.shields.io/badge/go-%3E%3D1.27-blue?style=flat-square" alt="Go">
</p>

`beli-cli` brings the full Beli mobile app surface to your terminal and AI agents: search and discover venues, inspect ratings and recommended dishes, manage rankings, bookmarks, notes, visits, photos, guides, social graph, feeds, notifications, and reservations, plus export your entire Beli history with full-resolution photos and Google Maps migration helpers.

## Highlights

- **Agent-first**: standardized JSON envelope (`--json`, `--pretty`), distinct stdout/stderr, typed error codes, and predictable exit codes
- **Safety-first**: `--read-only` (or `BELI_READONLY=1`), `--dry-run`, and `--confirm` gates on every remote write or delete
- **Auditable**: local JSONL mutation audit log (`beli audit list`) with strict `0600` file permissions
- **Full Beli app surface**: search, discovery, venue details, rankings, Want-to-Try bookmarks, review notes, visit dates, photo uploads/likes, guides, curated lists, challenges, followers/following, activity feeds, notifications, reservations, and raw `beli api` access
- **Bitwarden native login**: authenticate via `beli auth login --bw-item <item>` without storing passwords on disk
- **Data ownership & Google Maps migration**: `beli export` downloads all venues (with Google `place_id`), notes, and full-resolution photos, generating `export.json`, `reviews.csv`, and an offline `gmaps-helper.html` dashboard alongside `beli gmaps assist`

## Why

Beli is mobile-only (`beliapp.co/app/<username>` links redirect straight to the App Store), offers no web viewer or self-service export, and has no official API. `beli-cli` exposes your own Beli account as a fast, deterministic, auditable single binary so you can script your dining life, connect AI agents safely, back up every review and photo locally, and move reviews to Google Maps without vendor lock-in.

## Quickstart

### Install

macOS or Linux:

```shell
curl -fsSL https://raw.githubusercontent.com/thedavidweng/beli-cli/main/install.sh | sh
```

Windows:

```shell
powershell -ExecutionPolicy ByPass -c "irm https://raw.githubusercontent.com/thedavidweng/beli-cli/main/install.ps1 | iex"
```

<details>
<summary>Other installation methods</summary>

**Go:**

```shell
go install github.com/thedavidweng/beli-cli/cmd/beli@latest
```

**Manual download:** grab the archive for your platform from the [latest GitHub Release](https://github.com/thedavidweng/beli-cli/releases/latest), extract it, and place the `beli` binary on your `PATH`.

</details>

### Set up

Check your environment and sign in (using Bitwarden CLI, environment variables, or an existing 7-day refresh JWT):

```shell
beli doctor

# Recommended: pull credentials directly from Bitwarden CLI
export BW_SESSION="$(bw unlock --raw)"
beli auth login --bw-item beliapp.co

# Or via environment variables / refresh token
BELI_EMAIL="you@example.com" BELI_PASSWORD="..." beli auth login
beli auth login --refresh-token "<jwt>"
```

### Everyday usage

```shell
# Profile, stats, and search
beli profile
beli profile stats --json --pretty
beli search "ramen" --city "Vancouver, BC"

# Rankings, bookmarks, notes, and guides
beli rankings list --has-notes --min-score 8.5
beli bookmarks add 255504 --category RES --dry-run
beli bookmarks add 255504 --category RES --confirm
beli notes set 255504 "Crispy chicken and rich broth." --confirm
beli guides list --json

# Social, feed, notifications, and reservations
beli social following --json
beli feed list --tab yours --json
beli notifications unread
beli reservations priority --json

# Full local backup + Google Maps review kit
beli export --out ./exports/my-beli
beli gmaps open --dir ./exports/my-beli
beli gmaps assist --dir ./exports/my-beli --has-notes

# Experimental (macOS + cua-driver): batch-upload photo-only places without posting star ratings
beli gmaps upload-photos --dir ./exports/my-beli --dry-run
beli gmaps upload-photos --dir ./exports/my-beli --confirm
```

### Uninstall

```shell
# install.sh
curl -fsSL https://raw.githubusercontent.com/thedavidweng/beli-cli/main/install.sh | sh -s uninstall

# Go
rm "$(go env GOPATH)/bin/beli"
```

Remove local session and audit data if desired (`~/Library/Application Support/beli` on macOS, `~/.config/beli` on Linux).

## Documentation

- [Commands](COMMANDS.md): complete reference for every command group, subcommand, and flag
- [JSON Schema](JSON_SCHEMA.md): standardized JSON envelope, typed error codes, exit codes, and export schema
- [Security](SECURITY.md): session storage, read-only mode, confirmation gates, and audit logging
- [Glossary](GLOSSARY.md): Beli domain terminology
- [Contributing](CONTRIBUTING.md): local development setup, quality gates, and PR workflow

## Disclaimer

`beli-cli` is an independent, community-maintained project and is **not affiliated with, sponsored by, or endorsed by Beli Technologies, Inc. or Google LLC.** Use it only with your own account and respect rate limits.

## Acknowledgements

This project builds on community reverse-engineering work documented in:

- [`ProjectBarks/beli-api`](https://github.com/ProjectBarks/beli-api): HAR-based OpenAPI spec and multi-language Beli SDKs
- [`horse-3903/beli-api-spec`](https://github.com/horse-3903/beli-api-spec): Beli 10.2.0 OpenAPI 3.1 endpoint catalog and live response notes

## License

[Apache License 2.0](LICENSE)
