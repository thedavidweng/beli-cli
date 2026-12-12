package export

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path/filepath"
	"strings"
)

type StarThresholds struct {
	Five  float64
	Four  float64
	Three float64
	Two   float64
}

func DefaultStarThresholds() StarThresholds {
	return StarThresholds{Five: 8.5, Four: 7.0, Three: 5.0, Two: 3.0}
}

func ParseStarThresholds(spec string) (StarThresholds, error) {
	if strings.TrimSpace(spec) == "" {
		return DefaultStarThresholds(), nil
	}
	var t StarThresholds
	n, err := fmt.Sscanf(spec, "%f,%f,%f,%f", &t.Five, &t.Four, &t.Three, &t.Two)
	if err != nil || n != 4 {
		return StarThresholds{}, fmt.Errorf("invalid star thresholds %q: expected four comma-separated numbers like 8.5,7.0,5.0,3.0", spec)
	}
	if !(t.Five > t.Four && t.Four > t.Three && t.Three > t.Two && t.Two >= 0) {
		return StarThresholds{}, fmt.Errorf("star thresholds must strictly decrease: %q", spec)
	}
	return t, nil
}

func ScoreToStars(score float64, t StarThresholds) int {
	switch {
	case score >= t.Five:
		return 5
	case score >= t.Four:
		return 4
	case score >= t.Three:
		return 3
	case score >= t.Two:
		return 2
	default:
		return 1
	}
}

func GoogleMapsPlaceURL(placeID string, lat, lng float64, name string) string {
	q := strings.TrimSpace(name)
	if q == "" && (lat != 0 || lng != 0) {
		q = fmt.Sprintf("%.6f,%.6f", lat, lng)
	}
	if pid := strings.TrimSpace(placeID); pid != "" {
		if q == "" {
			q = pid
		}
		return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(q) + "&query_place_id=" + url.QueryEscape(pid)
	}
	if lat != 0 || lng != 0 {
		return fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", lat, lng)
	}
	return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(name)
}

func GoogleMapsWriteReviewURL(placeID string) string {
	pid := strings.TrimSpace(placeID)
	if pid == "" {
		return ""
	}
	return "https://search.google.com/local/writereview?placeid=" + url.QueryEscape(pid)
}

func BuildSuggestedReviewText(notes string, photos []PhotoExport) string {
	var parts []string
	trimmedNotes := strings.TrimSpace(notes)
	if trimmedNotes != "" {
		parts = append(parts, trimmedNotes)
	}

	notesLower := strings.ToLower(trimmedNotes)
	var dishes []string
	seen := make(map[string]struct{})
	for _, p := range photos {
		desc := strings.TrimSpace(p.Description)
		if desc == "" {
			continue
		}
		key := strings.ToLower(desc)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if trimmedNotes != "" && strings.Contains(notesLower, key) {
			continue
		}
		if p.FavoriteDish {
			dishes = append(dishes, desc+" (favorite)")
		} else {
			dishes = append(dishes, desc)
		}
	}
	if len(dishes) > 0 {
		if len(parts) > 0 {
			parts = append(parts, "Dishes: "+strings.Join(dishes, ", "))
		} else {
			parts = append(parts, "Ordered: "+strings.Join(dishes, ", "))
		}
	}
	return strings.Join(parts, "\n\n")
}

type helperViewData struct {
	Username     string
	ExportedAt   string
	OutputAbs    string
	Places       []helperPlaceView
	Categories   []string
	SeedDoneJSON template.JS
}

type helperPlaceView struct {
	PlaceExport
	StarsOn        string
	StarsOff       string
	ScoreTier      string
	AbsPhotoDir    string
	HasNotes       bool
	HasPhotos      bool
	LocationString string
}

var categoryLabels = map[string]string{
	"RES": "Restaurant",
	"BAR": "Bar",
	"COF": "Coffee & tea",
	"DES": "Dessert",
	"BAK": "Bakery",
}

func categoryLabel(code string) string {
	if l, ok := categoryLabels[code]; ok {
		return l
	}
	return code
}

func scoreTier(score float64) string {
	switch {
	case score >= 7:
		return "hi"
	case score >= 4:
		return "mid"
	default:
		return "lo"
	}
}

func WriteGoogleMapsHelperHTML(w io.Writer, ds *Dataset, outputDir string) error {
	absOut, err := filepath.Abs(outputDir)
	if err != nil {
		absOut = outputDir
	}

	views := make([]helperPlaceView, 0, len(ds.Places))
	for i := range ds.Places {
		p := ds.Places[i]
		absPhotoDir := ""
		if p.PhotoDir != "" {
			absPhotoDir = filepath.Join(absOut, filepath.FromSlash(p.PhotoDir))
		}
		locParts := make([]string, 0, 2)
		for _, s := range []string{p.Neighborhood, p.City} {
			if strings.TrimSpace(s) != "" {
				locParts = append(locParts, strings.TrimSpace(s))
			}
		}
		if strings.TrimSpace(p.City) == "" && strings.TrimSpace(p.Country) != "" {
			locParts = append(locParts, strings.TrimSpace(p.Country))
		}
		stars := min(max(p.SuggestedStars, 0), 5)
		views = append(views, helperPlaceView{
			PlaceExport:    p,
			StarsOn:        strings.Repeat("★", stars),
			StarsOff:       strings.Repeat("★", 5-stars),
			ScoreTier:      scoreTier(p.Score),
			AbsPhotoDir:    absPhotoDir,
			HasNotes:       strings.TrimSpace(p.Notes) != "",
			HasPhotos:      len(p.Photos) > 0,
			LocationString: strings.Join(locParts, " · "),
		})
	}

	seedIDs := []int{}
	if prog, err := LoadProgress(outputDir); err == nil && len(prog.CompletedBusinessIDs) > 0 {
		seedIDs = prog.CompletedBusinessIDs
	}
	seedRaw, err := json.Marshal(seedIDs)
	if err != nil {
		seedRaw = []byte("[]")
	}

	data := helperViewData{
		Username:     ds.User.Username,
		ExportedAt:   ds.ExportedAt,
		OutputAbs:    absOut,
		Places:       views,
		Categories:   ds.Summary.Categories,
		SeedDoneJSON: template.JS(seedRaw),
	}
	return helperHTMLTmpl.Execute(w, data)
}

var helperHTMLTmpl = template.Must(template.New("gmaps-helper").Funcs(template.FuncMap{"catLabel": categoryLabel}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Beli → Google Maps · @{{.Username}}</title>
<style>
  :root {
    color-scheme: light dark;
    --bg:#F6F7F7; --card:#FFFFFF; --sunken:#F3F5F5; --fg:#111819; --muted:#66706F; --faint:#98A09F;
    --line:rgba(15,23,24,0.08); --line-strong:rgba(15,23,24,0.14);
    --brand:#0A4F54; --brand-press:#08474C; --brand-soft:rgba(10,79,84,0.08); --on-brand:#FFFFFF;
    --hi:#127A68; --mid:#B97812; --lo:#D95B43; --star:#E3A52F; --star-off:rgba(15,23,24,0.12);
    --ease-out:cubic-bezier(0.23,1,0.32,1); --ease-spring:cubic-bezier(0.34,1.56,0.64,1);
    --gap:12px;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg:#0E1011; --card:#16191B; --sunken:#1B1F21; --fg:#ECEFEF; --muted:#9AA3A3; --faint:#6E7777;
      --line:rgba(255,255,255,0.07); --line-strong:rgba(255,255,255,0.13);
      --brand:#2BA3AA; --brand-press:#1D8A91; --brand-soft:rgba(43,163,170,0.14); --on-brand:#06292B;
      --hi:#3CC1A4; --mid:#E0A43A; --lo:#E8735A; --star:#E8B04A; --star-off:rgba(255,255,255,0.12);
    }
  }
  html { box-sizing:border-box; -webkit-text-size-adjust:100%; }
  html *, html *::before, html *::after { box-sizing:inherit; }
  body { margin:0; font:14px/1.5 -apple-system,BlinkMacSystemFont,"Inter","SF Pro Text","Segoe UI",sans-serif; background:var(--bg); color:var(--fg); -webkit-font-smoothing:antialiased; }
  button, input, select, textarea { font:inherit; color:inherit; }
  :focus-visible { outline:2px solid var(--brand); outline-offset:2px; }
  .num { font-variant-numeric:tabular-nums; }

  .bar { position:sticky; top:0; z-index:10; display:flex; align-items:center; gap:16px; padding:10px 24px; background:color-mix(in srgb, var(--bg) 82%, transparent); -webkit-backdrop-filter:saturate(1.6) blur(14px); backdrop-filter:saturate(1.6) blur(14px); border-bottom:1px solid var(--line); }
  .brand { display:flex; align-items:center; gap:10px; flex:none; }
  .brand svg { width:28px; height:28px; display:block; }
  .brand b { font-size:19px; font-weight:800; letter-spacing:-0.02em; color:var(--brand); line-height:1; }
  .brand span { color:var(--muted); font-size:13px; }
  .prog { display:grid; gap:5px; width:120px; flex:none; }
  .prog-label { font-size:12px; color:var(--muted); display:flex; justify-content:space-between; }
  .prog-label strong { color:var(--fg); font-weight:600; }
  .meter { height:3px; border-radius:3px; background:var(--line-strong); overflow:hidden; }
  .meter i { display:block; height:100%; background:var(--brand); transform-origin:left; transform:scaleX(0); transition:transform 400ms var(--ease-out); }
  .tools { margin-left:auto; display:flex; align-items:center; gap:8px; min-width:0; }
  .io { display:flex; gap:6px; flex:none; }

  .field, .btn { height:34px; border-radius:10px; border:1px solid var(--line-strong); background:var(--card); }
  .field { padding:0 12px; min-width:0; transition:border-color 150ms ease, box-shadow 150ms ease; }
  .field:focus { outline:none; border-color:var(--brand); box-shadow:0 0 0 3px var(--brand-soft); }
  #q { width:220px; }
  #q::placeholder { color:var(--faint); }
  select.field { -webkit-appearance:none; appearance:none; padding-right:30px; cursor:pointer; background:var(--card) url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='6' fill='none' stroke='%238A9294' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M1 1l4 4 4-4'/%3E%3C/svg%3E") no-repeat right 11px center; }

  .btn { display:inline-flex; align-items:center; justify-content:center; gap:6px; padding:0 12px; color:var(--fg); font-weight:500; font-size:13px; text-decoration:none; white-space:nowrap; cursor:pointer; transition:background-color 150ms ease, border-color 150ms ease, transform 160ms var(--ease-out); }
  .btn:active { transform:scale(0.97); }
  .btn.primary { background:var(--brand); border-color:transparent; color:var(--on-brand); font-weight:600; }
  .btn.quiet { border-color:transparent; background:transparent; color:var(--muted); }
  @media (hover:hover) {
    .btn:hover { border-color:var(--line-strong); background:var(--sunken); }
    .btn.primary:hover { background:var(--brand-press); }
    .btn.quiet:hover { color:var(--fg); }
  }

  main { max-width:800px; margin:0 auto; padding:20px 16px 48px; display:flex; flex-direction:column; gap:var(--gap); }
  .card { background:var(--card); border:1px solid var(--line); border-radius:16px; padding:16px 18px; display:grid; gap:12px; }
  .card.leaving { overflow:hidden; pointer-events:none; }
  .card > :not(.head) { margin-left:58px; }
  .head { display:flex; align-items:flex-start; gap:14px; }
  .score { --tier:var(--hi); position:relative; flex:none; width:44px; height:44px; border-radius:50%; display:grid; place-items:center; background:conic-gradient(var(--tier) calc(var(--s) * 36deg), color-mix(in srgb, var(--tier) 16%, transparent) 0); }
  .score::before { content:""; position:absolute; inset:2.5px; border-radius:50%; background:color-mix(in srgb, var(--tier) 7%, var(--card)); }
  .score span { position:relative; font-size:14px; font-weight:700; letter-spacing:-0.02em; color:var(--tier); font-variant-numeric:tabular-nums; }
  .tier-mid { --tier:var(--mid); }
  .tier-lo { --tier:var(--lo); }
  .info { flex:1; min-width:0; }
  .title { margin:0; font-size:16px; font-weight:650; line-height:1.3; letter-spacing:-0.01em; text-wrap:balance; }
  .sub, .sub2 { margin:2px 0 0; font-size:13px; color:var(--muted); }
  .sub2 { display:flex; align-items:center; gap:8px; font-size:12px; color:var(--faint); }
  .stars { color:var(--star); letter-spacing:1px; font-size:12px; }
  .stars .off { color:var(--star-off); }

  .done { flex:none; display:inline-flex; align-items:center; gap:7px; height:32px; padding:0 12px 0 8px; border-radius:999px; border:1px solid var(--line-strong); font-size:13px; font-weight:500; color:var(--muted); cursor:pointer; user-select:none; -webkit-tap-highlight-color:transparent; transition:background-color 200ms ease, border-color 200ms ease, color 200ms ease, transform 160ms var(--ease-out); }
  .done:active { transform:scale(0.96); }
  .done input { position:absolute; opacity:0; width:1px; height:1px; margin:0; pointer-events:none; }
  .check { width:18px; height:18px; border-radius:50%; border:1.5px solid var(--line-strong); display:grid; place-items:center; transition:background-color 200ms ease, border-color 200ms ease, transform 300ms var(--ease-spring); }
  .check svg { width:12px; height:12px; fill:none; stroke:var(--on-brand); stroke-width:2.2; stroke-linecap:round; stroke-linejoin:round; stroke-dasharray:14; stroke-dashoffset:14; transition:stroke-dashoffset 240ms var(--ease-out) 40ms; }
  .done:has(input:checked) { background:var(--brand-soft); border-color:transparent; color:var(--brand); }
  .done input:checked + .check { background:var(--brand); border-color:var(--brand); transform:scale(1.08); }
  .done input:checked + .check svg { stroke-dashoffset:0; }
  .done input:focus-visible + .check { outline:2px solid var(--brand); outline-offset:2px; }
  @media (hover:hover) { .done:hover { color:var(--fg); } }
  .card.is-done .info, .card.is-done .score, .card.is-done > :not(.head) { opacity:0.5; transition:opacity 200ms ease; }

  .draft { display:block; width:calc(100% - 58px); min-height:44px; max-height:40vh; field-sizing:content; resize:vertical; padding:10px 12px; border-radius:12px; border:1px solid transparent; background:var(--sunken); line-height:1.5; transition:border-color 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .draft::placeholder { color:var(--faint); }
  .draft:focus { outline:none; background:var(--card); border-color:var(--brand); box-shadow:0 0 0 3px var(--brand-soft); }
  .actions { display:flex; flex-wrap:wrap; gap:6px; align-items:center; }

  .gallery { display:flex; gap:10px; overflow-x:auto; padding-bottom:2px; scrollbar-width:thin; }
  .thumb { flex:none; width:112px; display:grid; gap:6px; align-content:start; }
  .thumb a { display:block; border-radius:10px; overflow:hidden; background:var(--sunken); box-shadow:inset 0 0 0 1px var(--line); }
  .thumb img { display:block; width:112px; height:84px; object-fit:cover; transition:transform 300ms var(--ease-out); }
  @media (hover:hover) { .thumb a:hover img { transform:scale(1.04); } }
  .cap { display:flex; align-items:flex-start; gap:4px; font-size:12px; line-height:1.35; color:var(--muted); }
  .cap span { flex:1; min-width:0; display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden; }
  .fav { color:var(--star); }
  .copy-caption { flex:none; width:22px; height:22px; margin:-3px -4px 0 0; padding:0; display:grid; place-items:center; border:0; border-radius:6px; background:transparent; color:var(--faint); cursor:pointer; transition:color 150ms ease, background-color 150ms ease, transform 160ms var(--ease-out); }
  .copy-caption svg { width:13px; height:13px; fill:none; stroke:currentColor; stroke-width:1.6; }
  .copy-caption:active { transform:scale(0.9); }
  @media (hover:hover) { .copy-caption:hover { color:var(--fg); background:var(--sunken); } }

  .empty { margin:56px auto; text-align:center; color:var(--muted); }
  .empty strong { display:block; color:var(--fg); font-size:15px; font-weight:600; }
  footer { max-width:800px; margin:0 auto; padding:0 16px 40px; text-align:center; font-size:12px; color:var(--faint); }
  .toast { position:fixed; left:50%; bottom:24px; z-index:20; padding:9px 14px; border-radius:999px; background:#111819; color:#fff; font-size:13px; font-weight:500; box-shadow:0 8px 24px rgba(0,0,0,0.18); opacity:0; transform:translate(-50%, 8px); pointer-events:none; transition:opacity 200ms var(--ease-out), transform 200ms var(--ease-out); }
  .toast.show { opacity:1; transform:translate(-50%, 0); }

  @media (max-width:760px) {
    .bar { flex-wrap:wrap; gap:10px 12px; padding:10px 16px; }
    .brand span { display:none; }
    .prog { flex:1; width:auto; }
    .io { order:1; }
    .tools { order:2; width:100%; margin-left:0; flex-wrap:wrap; }
    #q { flex:1 1 100%; width:auto; }
    .tools select { flex:1 1 0; }
    main { padding:12px 12px 40px; }
    .card { padding:14px; border-radius:14px; }
    .card > :not(.head) { margin-left:0; }
    .draft { width:100%; }
    .head { gap:12px; }
    .actions .btn.primary { flex:1 1 100%; }
    .actions .btn:not(.primary) { flex:1 1 auto; padding:0 8px; }
    .wide { display:none; }
  }
  @media (prefers-reduced-motion: reduce) {
    html *, html *::before, html *::after { transition-duration:0s !important; }
  }
</style>
</head>
<body>
<header class="bar">
  <div class="brand">
    <svg viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="8" fill="#0A4F54"/><circle cx="15" cy="18" r="8.2" fill="none" stroke="#fff" stroke-width="2"/><path d="M12.3 14v8M17.7 14v8" stroke="#fff" stroke-width="2" stroke-linecap="round"/><circle cx="24.5" cy="8.5" r="3" fill="#E8735A"/></svg>
    <b>beli</b><span>to Google Maps</span>
  </div>
  <div class="prog" title="Places marked done">
    <div class="prog-label num"><span><strong id="progress">0 / {{len .Places}}</strong> done</span></div>
    <div class="meter" aria-hidden="true"><i id="progressBar"></i></div>
  </div>
  <div class="tools">
    <input id="q" class="field" type="search" placeholder="Search places or cities" aria-label="Search places or cities">
    <select id="cat" class="field" aria-label="Category">
      <option value="">All categories</option>
      {{range .Categories}}<option value="{{.}}">{{catLabel .}}</option>{{end}}
    </select>
    <select id="filter" class="field" aria-label="Show">
      <option value="pending" selected>Pending only</option>
      <option value="all">All places</option>
      <option value="done">Done only</option>
      <option value="notes">Has Beli notes</option>
      <option value="photos">Has photos</option>
      <option value="photos-only">Photos only (no notes)</option>
    </select>
  </div>
  <div class="io">
    <button id="importProgressBtn" class="btn quiet" type="button" title="Load a gmaps-progress.json file">Load</button>
    <input id="importProgress" type="file" accept="application/json,.json" hidden>
    <button id="exportProgress" class="btn" type="button" title="Download gmaps-progress.json">Save</button>
  </div>
</header>
<main id="list">
{{range .Places}}
<article class="card" data-id="{{.BusinessID}}" data-cat="{{.Category}}" data-notes="{{.HasNotes}}" data-photos="{{.HasPhotos}}" data-search="{{.Name}} {{.City}} {{.Country}} {{.Neighborhood}}">
  <div class="head">
    <div class="score tier-{{.ScoreTier}}" style="--s:{{printf "%.1f" .Score}}" title="Beli score"><span>{{printf "%.1f" .Score}}</span></div>
    <div class="info">
      <h2 class="title">{{.Name}}</h2>
      <p class="sub">{{with .LocationString}}{{.}} · {{end}}{{catLabel .Category}}</p>
      <p class="sub2"><span class="stars" role="img" aria-label="Suggested Google rating: {{.SuggestedStars}} of 5" title="Suggested Google rating: {{.SuggestedStars}} of 5">{{.StarsOn}}<span class="off">{{.StarsOff}}</span></span>{{if .LatestVisitDate}}<span class="num">Visited {{.LatestVisitDate}}</span>{{end}}</p>
    </div>
    <label class="done"><input type="checkbox" class="done-toggle" data-id="{{.BusinessID}}"><span class="check" aria-hidden="true"><svg viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-6.5"/></svg></span>Done</label>
  </div>
  <textarea class="draft" data-id="{{.BusinessID}}" rows="2" aria-label="Review for {{.Name}}" placeholder="Write your Google Maps review">{{.SuggestedReviewText}}</textarea>
  <div class="actions">
    <a class="btn primary" href="{{.GoogleMapsURL}}" target="_blank" rel="noopener">Add Photos / Review</a>
    {{if .GoogleMapsWriteReviewURL}}<a class="btn" href="{{.GoogleMapsWriteReviewURL}}" target="_blank" rel="noopener">Quick Rate</a>{{end}}
    <button type="button" class="btn quiet copy-review" data-id="{{.BusinessID}}">Copy Review</button>
    {{if .AbsPhotoDir}}<button type="button" class="btn quiet copy-path" data-path="{{.AbsPhotoDir}}"><span>Copy <span class="wide">Photo </span>Folder</span><span class="num">({{len .Photos}})</span></button>{{end}}
  </div>
  {{if .Photos}}
  <div class="gallery">
    {{range .Photos}}
    <figure class="thumb" style="margin:0">
      {{if .LocalPath}}<a href="{{.LocalPath}}" target="_blank"><img src="{{.LocalPath}}" loading="lazy" alt="{{.Description}}"></a>{{end}}
      {{if .Description}}<figcaption class="cap">{{if .FavoriteDish}}<b class="fav" title="Favorite dish" aria-label="Favorite dish">★</b>{{end}}<span>{{.Description}}</span><button type="button" class="copy-caption" data-caption="{{.Description}}" aria-label="Copy caption" title="Copy caption"><svg viewBox="0 0 16 16" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="2"/><path d="M10.5 3.5v-.5a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 3v5A1.5 1.5 0 0 0 4 9.5h.5"/></svg></button></figcaption>{{end}}
    </figure>
    {{end}}
  </div>
  {{end}}
</article>
{{end}}
<p id="empty" class="empty" hidden><strong>Nothing to show</strong>Try another filter or search.</p>
</main>
<footer>Exported for @{{.Username}} · <span class="num">{{.ExportedAt}}</span> · Progress is saved in this browser</footer>
<div id="toast" class="toast" role="status" aria-live="polite"></div>
<script>
const DONE_KEY = "beli_gmaps_done_v1";
const DRAFT_KEY = "beli_gmaps_draft_v1";
const SEED_DONE = {{.SeedDoneJSON}};
const done = new Set([...JSON.parse(localStorage.getItem(DONE_KEY) || "[]"), ...SEED_DONE]);
if (SEED_DONE.length > 0) localStorage.setItem(DONE_KEY, JSON.stringify([...done]));
const drafts = JSON.parse(localStorage.getItem(DRAFT_KEY) || "{}");
const cards = [...document.querySelectorAll(".card")];
const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
const toast = document.getElementById("toast");
let toastTimer;
function notify(msg) {
  toast.textContent = msg;
  toast.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("show"), 1800);
}
function updateProgress() {
  const total = cards.length;
  const n = cards.filter(el => done.has(Number(el.dataset.id))).length;
  document.getElementById("progress").textContent = n + " / " + total;
  document.getElementById("progressBar").style.transform = "scaleX(" + (total ? n / total : 0) + ")";
}
function matches(el) {
  const q = document.getElementById("q").value.trim().toLowerCase();
  const cat = document.getElementById("cat").value;
  const f = document.getElementById("filter").value;
  const isDone = done.has(Number(el.dataset.id));
  if (q && !el.dataset.search.toLowerCase().includes(q)) return false;
  if (cat && el.dataset.cat !== cat) return false;
  if (f === "pending" && isDone) return false;
  if (f === "done" && !isDone) return false;
  if (f === "notes" && el.dataset.notes !== "true") return false;
  if (f === "photos" && el.dataset.photos !== "true") return false;
  if (f === "photos-only" && (el.dataset.notes === "true" || el.dataset.photos !== "true")) return false;
  return true;
}
function applyFilters() {
  let visible = 0;
  cards.forEach(el => {
    el.classList.toggle("is-done", done.has(Number(el.dataset.id)));
    const show = matches(el);
    el.style.display = show ? "" : "none";
    if (show) visible++;
  });
  document.getElementById("empty").hidden = visible > 0;
}
function collapse(el) {
  el.classList.add("leaving");
  const gap = getComputedStyle(document.getElementById("list")).rowGap;
  const anim = el.animate([
    { height: el.offsetHeight + "px", opacity: 1, marginBottom: "0px" },
    { height: "0px", opacity: 0, paddingTop: "0px", paddingBottom: "0px", borderWidth: "0px", marginBottom: "-" + gap }
  ], { duration: 320, easing: "cubic-bezier(0.23, 1, 0.32, 1)", fill: "forwards" });
  anim.onfinish = () => {
    applyFilters();
    el.classList.remove("leaving");
    anim.cancel();
  };
}
document.querySelectorAll(".done-toggle").forEach(cb => {
  const id = Number(cb.dataset.id);
  const card = cb.closest(".card");
  cb.checked = done.has(id);
  cb.addEventListener("change", () => {
    if (cb.checked) done.add(id); else done.delete(id);
    localStorage.setItem(DONE_KEY, JSON.stringify([...done]));
    updateProgress();
    card.classList.toggle("is-done", cb.checked);
    clearTimeout(card.leaveTimer);
    if (matches(card) || reduceMotion.matches) { applyFilters(); return; }
    card.leaveTimer = setTimeout(() => collapse(card), 280);
  });
});
document.querySelectorAll(".draft").forEach(ta => {
  const id = ta.dataset.id;
  if (drafts[id] !== undefined) ta.value = drafts[id];
  ta.addEventListener("input", () => {
    drafts[id] = ta.value;
    localStorage.setItem(DRAFT_KEY, JSON.stringify(drafts));
  });
});
document.querySelectorAll(".copy-review").forEach(btn => {
  btn.addEventListener("click", async () => {
    const ta = document.querySelector('.draft[data-id="' + btn.dataset.id + '"]');
    await navigator.clipboard.writeText(ta.value);
    notify("Review copied");
  });
});
document.querySelectorAll(".copy-path").forEach(btn => {
  btn.addEventListener("click", async () => {
    await navigator.clipboard.writeText(btn.dataset.path);
    notify("Folder path copied. In the file picker, press Cmd+Shift+G and paste");
  });
});
document.querySelectorAll(".copy-caption").forEach(btn => {
  btn.addEventListener("click", async () => {
    await navigator.clipboard.writeText(btn.dataset.caption);
    notify("Caption copied");
  });
});
document.getElementById("importProgressBtn").addEventListener("click", () => {
  document.getElementById("importProgress").click();
});
document.getElementById("importProgress").addEventListener("change", async (ev) => {
  const file = ev.target.files && ev.target.files[0];
  if (!file) return;
  try {
    const parsed = JSON.parse(await file.text());
    const ids = Array.isArray(parsed) ? parsed : (parsed.completed_business_ids || []);
    ids.forEach(id => done.add(Number(id)));
    localStorage.setItem(DONE_KEY, JSON.stringify([...done]));
    document.querySelectorAll(".done-toggle").forEach(cb => { cb.checked = done.has(Number(cb.dataset.id)); });
    updateProgress();
    applyFilters();
    notify("Loaded " + ids.length + " completed place(s)");
  } catch (_) {
    notify("That file is not a valid progress JSON");
  }
  ev.target.value = "";
});
document.getElementById("exportProgress").addEventListener("click", () => {
  const blob = new Blob([JSON.stringify({ completed_business_ids: [...done] }, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "gmaps-progress.json";
  a.click();
});
["q", "cat", "filter"].forEach(id => {
  const el = document.getElementById(id);
  el.addEventListener("input", applyFilters);
  el.addEventListener("change", applyFilters);
});
updateProgress();
applyFilters();
</script>
</body>
</html>
`))
