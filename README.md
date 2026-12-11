# beli-cli

Go command-line tool (`beli`) to export your own Beli restaurant rankings, review notes, and uploaded photos, and streamline submitting them to Google Maps.

> Unofficial tool for backing up and migrating your own Beli account data. Not affiliated with or endorsed by Beli or Google.

## Why

Beli share links (`beliapp.co/app/<username>`) redirect to the App Store and have no web profile viewer. Meanwhile, Google Maps does not provide an official API for individual users to post reviews or photos.

`beli-cli` bridges both:

1. Authenticates to Beli's backend API with your own account (including direct Bitwarden CLI `bw` integration) and stores only a `0600` local JWT session file.
2. Exports every ranked venue across all categories (`RES`, `BAR`, `COF`, `DES`, `BAK`), including each venue's Google Maps `place_id`, your 0-10 score, visit dates, active review `NOTES`, and full-resolution photos with captions and favorite-dish flags.
3. Generates an offline Google Maps review kit (`export.json`, `reviews.csv`, per-venue `photos/` folders, and `gmaps-helper.html`) plus an interactive terminal workflow (`beli gmaps assist`) that opens the exact Google Maps write-review link (`https://search.google.com/local/writereview?placeid=...`), copies your review draft to the clipboard, and reveals the venue's photos.

## Quickstart

### Build

```sh
go build -o beli ./cmd/beli
```

### Log in

Using Bitwarden CLI (recommended, never stores your password on disk):

```sh
export BW_SESSION="$(bw unlock --raw)"
./beli auth login --bw-item beliapp.co
```

Or with environment variables / flags / an existing 7-day refresh JWT:

```sh
BELI_EMAIL="you@example.com" BELI_PASSWORD="..." ./beli auth login
./beli auth login --refresh-token "<jwt>"
```

Check session status:

```sh
./beli auth status
./beli profile
```

### Export rankings, notes, and photos

```sh
./beli export --out ./exports/my-beli
```

Useful flags:

- `--photos=false`: metadata only (`export.json`, `reviews.csv`, `gmaps-helper.html`)
- `--only-with-content`: export only places that have notes or photos
- `--category RES,COF`: limit to specific Beli category codes
- `--star-thresholds 8.5,7.0,5.0,3.0`: map Beli 0-10 scores to Google Maps 5/4/3/2/1 stars
- `--include-bookmarks`: also export Want-to-Try bookmarks
- `--dry-run`: preview counts without writing files
- `--open-helper`: launch `gmaps-helper.html` in your browser when done

Re-running `beli export` into the same directory skips already-downloaded photos automatically.

### Submit to Google Maps

Option 1: offline HTML review dashboard:

```sh
./beli gmaps open --dir ./exports/my-beli
```

Search or filter by category, notes, or photos, tweak your review text, click **Copy Review**, **Copy Photo Folder**, and **Write Google Maps Review**, and check off each place as you go.

Option 2: interactive terminal workflow:

```sh
./beli gmaps assist --dir ./exports/my-beli --has-notes
```

Press `o` (or Enter) to copy the review draft to your clipboard, open that venue's photo folder in Finder, and open the Google Maps write-review form in one step; press `d` to mark done (saved in `gmaps-progress.json`).

## Development

```sh
mise run gate
```

Runs `gofumpt`, `go build`, `go test`, `golangci-lint`, GitHub Actions workflow checks (`jactionlint` and `zizmor`), and repository convention checks.

## License

Apache-2.0. See [LICENSE](LICENSE).
