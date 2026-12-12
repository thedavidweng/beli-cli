# Commands

`beli-cli` covers the full Beli mobile app capability surface with a consistent, agent-friendly command tree.

## Global Flags

Every command accepts:

| Flag | Default | Description |
| --- | --- | --- |
| `--json` | `false` | Emit standardized JSON envelope on stdout |
| `--pretty` | `false` | Pretty-print JSON output |
| `--read-only` | `false` | Block all remote writes (also honors `BELI_READONLY=1`) |
| `--dry-run` | `false` | Preview remote writes (`planned_mutations`) without executing |
| `--confirm` | `false` | Confirm remote write or destructive operations |
| `--session-file <path>` | user config dir | Override `session.json` path (or `BELI_SESSION_FILE`) |
| `--audit-file <path>` | user config dir | Override `audit.jsonl` path (or `BELI_AUDIT_FILE`) |

## Domain Coverage

| Domain | Capabilities | Command |
| --- | --- | --- |
| **Auth** | Login (email, phone, Bitwarden `bw`, refresh JWT), status, refresh, logout | `beli auth` |
| **Profile** | Signed-in profile, rank/streak/average stats, member lookup, referral link & invites | `beli profile` |
| **Settings** | Read and update EAV user settings | `beli settings` |
| **Search** | Search venues, cuisines, neighborhoods, and lists with city bias | `beli search` |
| **Discover** | Trending venues, city popular lists, similar places, all/top cities, cuisines, filter facets | `beli discover` |
| **Places** | Aggregated venue info, recommended dishes, community/following photos, histograms, share links | `beli place` |
| **Rankings** | List with filters, rank a venue (3-step Beli flow + optional note), soft-delete ranking | `beli rankings` |
| **Bookmarks** | List Want-to-Try venues, check status, add, remove, mutual bookmarks with friends | `beli bookmarks` |
| **Notes** | List active notes, write/update note, clear note | `beli notes` |
| **Visits** | List and add venue visit dates | `beli visits` |
| **Photos** | List user photos, upload photo with caption/favorite flag, like, unlike | `beli photos` |
| **Guides** | List user guides and guide items, inspect guide detail, create guide, add/remove guide items | `beli guides` |
| **Lists** | Beli curated lists, curated cities, shortlist, featured list challenges | `beli lists` |
| **Social** | Followers, following, follow requests, user search, leaderboard, taste affinity, shared meals, follow/unfollow | `beli social` |
| **Feed** | Personal newsfeed, profile feed, aggregated following rankings, single feed item hydration | `beli feed` |
| **Notifications** | List in-app notifications, unread count, mark all read | `beli notifications` |
| **Reservations** | Booked reservations (past/upcoming), priority credits, shared postings, availability | `beli reservations` |
| **Export** | Full backup (`export.json`, `reviews.csv`, `gmaps-helper.html`, resumable full-res `photos/`) | `beli export` |
| **Google Maps** | Synced HTML dashboard, interactive assistant, and experimental CUA batch photo uploader | `beli gmaps` |
| **Raw API** | Authenticated escape hatch to any Beli backend endpoint (`api` or `onboard` host) | `beli api` |
| **Audit** | Inspect local JSONL remote mutation audit log | `beli audit` |
| **Doctor** | Check session permissions, JWT expiry, Bitwarden CLI, and live API health | `beli doctor` |
| **Completion** | Generate `bash`, `zsh`, `fish`, or `powershell` shell completions | `beli completion` |
| **Version** | Show semantic version, commit SHA, and build metadata | `beli version` |

## Command Reference

### `beli auth`

```shell
beli auth login --bw-item beliapp.co [--bw-session <key>]
beli auth login --email you@example.com --password "..."
beli auth login --refresh-token "<jwt>"
beli auth status
beli auth refresh
beli auth logout
```

### `beli profile` & `beli settings`

```shell
beli profile [show]
beli profile stats [--user <uuid>] [--year 2026]
beli profile member <username-or-uuid>
beli profile referrals
beli settings list
beli settings set <field_name> <value> --confirm
```

### `beli search`, `beli discover`, `beli place`

```shell
beli search "sushi" --city "Tokyo, Japan"
beli discover trending --category RES --limit 20
beli discover popular "Vancouver, BC" --category COF
beli discover similar <business_id> --category RES --limit 5
beli discover cities [--top] [--query "vancouver"]
beli discover cuisines
beli discover filters

beli place info <business_id> [--category RES]
beli place dishes <business_id>
beli place photos <business_id> [--following] [--page 1] [--page-size 20] [--query "ramen"]
beli place scores <business_id>
beli place link <business_id>
```

### `beli rankings`, `beli bookmarks`, `beli notes`, `beli visits`, `beli photos`

```shell
beli rankings list [--category RES,COF] [--city "Vancouver"] [--min-score 8.0] [--has-notes] [--has-photos] [--limit 50]
beli rankings add <business_id> --category RES [--value 9.0] [--visit-date 2026-08-07] [--note "Great broth"] --confirm
beli rankings delete <business_id> --confirm

beli bookmarks list [--category RES]
beli bookmarks status <business_id>
beli bookmarks add <business_id> --category RES --confirm
beli bookmarks remove <business_id> --category RES --confirm
beli bookmarks mutual <other_user_uuid>

beli notes list [--business <id>]
beli notes set <business_id> "Must order the duck." --confirm
beli notes delete <business_id> --confirm

beli visits list <business_id>
beli visits add <business_id> 2026-12-01 --confirm

beli photos list [--business <id>]
beli photos upload <business_id> ./dish.jpg --caption "Tonkotsu Ramen" --favorite-dish --confirm
beli photos like <photo_id> --confirm
beli photos unlike <photo_id> --confirm
```

### `beli guides` & `beli lists`

```shell
beli guides list [--user <uuid>]
beli guides items [--user <uuid>]
beli guides show <guide_id>
beli guides create "Best Late Night Spots" --city "Vancouver, BC" --description "Open past midnight" --confirm
beli guides add-item <guide_id> <business_id> --note "Order spicy" --confirm
beli guides remove-item <business_id> --confirm

beli lists published [--user <uuid>]
beli lists cities
beli lists shortlist
beli lists challenges
```

### `beli social`, `beli feed`, `beli notifications`, `beli reservations`

```shell
beli social followers [--user <uuid>]
beli social following [--user <uuid>]
beli social requests
beli social search "alice"
beli social leaderboard
beli social affinity <other_user_uuid>
beli social shared-meals <other_user_uuid>
beli social follow <user_uuid> --confirm
beli social unfollow <follow_edge_id> --confirm

beli feed list [--tab yours|profile]
beli feed following [--category RES]
beli feed item <business_id>

beli notifications list
beli notifications unread
beli notifications mark-read --confirm

beli reservations booked
beli reservations priority
beli reservations postings
beli reservations available
```

### `beli export`, `beli gmaps`, `beli api`, `beli audit`, `beli doctor`

```shell
beli export --out ./exports/my-beli [--photos=true] [--category RES,COF] [--only-with-content] [--include-bookmarks] [--concurrency 6] [--star-thresholds 8.5,7.0,5.0,3.0] [--open-helper]
beli gmaps open --dir ./exports/my-beli
beli gmaps assist --dir ./exports/my-beli [--mode place|review] [--category RES] [--has-notes] [--has-photos] [--all]

# Experimental (macOS + cua-driver): batch-upload photo-only places via '+ Add photos & videos'
beli gmaps upload-photos --dir ./exports/my-beli --dry-run
beli gmaps upload-photos --dir ./exports/my-beli [--browser "Google Chrome"] [--photos-only=true] [--limit 10] --confirm

beli api GET /api/top-cities/
beli api POST /api/add-bookmark/ --body '{"user_id":"...","business_id":123,"category":"RES"}' --confirm

beli audit list [--limit 50]
beli doctor
beli completion zsh
beli version
```
