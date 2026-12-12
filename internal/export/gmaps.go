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
	StarsLabel     string
	AbsPhotoDir    string
	HasNotes       bool
	HasPhotos      bool
	LocationString string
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
		locParts := make([]string, 0, 3)
		for _, s := range []string{p.Neighborhood, p.City, p.Country} {
			if strings.TrimSpace(s) != "" {
				locParts = append(locParts, strings.TrimSpace(s))
			}
		}
		views = append(views, helperPlaceView{
			PlaceExport:    p,
			StarsLabel:     strings.Repeat("★", p.SuggestedStars) + strings.Repeat("☆", 5-p.SuggestedStars),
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

var helperHTMLTmpl = template.Must(template.New("gmaps-helper").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Beli → Google Maps Review Helper ({{.Username}})</title>
<style>
  :root { color-scheme: light dark; --bg:#f7f7f5; --card:#ffffff; --fg:#18181b; --muted:#71717a; --border:#e4e4e7; --accent:#0f766e; --done:#15803d; }
  @media (prefers-color-scheme: dark) { :root { --bg:#111113; --card:#1c1c20; --fg:#f4f4f5; --muted:#a1a1aa; --border:#2e2e35; --accent:#14b8a6; --done:#22c55e; } }
  * { box-sizing:border-box; }
  body { margin:0; font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; background:var(--bg); color:var(--fg); }
  header { position:sticky; top:0; z-index:10; background:var(--card); border-bottom:1px solid var(--border); padding:14px 20px; display:flex; flex-wrap:wrap; gap:10px; align-items:center; justify-content:space-between; }
  h1 { margin:0; font-size:16px; }
  .meta { color:var(--muted); font-size:12px; }
  .controls { display:flex; flex-wrap:wrap; gap:8px; align-items:center; }
  input, select, button { font:inherit; padding:6px 10px; border-radius:6px; border:1px solid var(--border); background:var(--card); color:var(--fg); }
  button { cursor:pointer; }
  button.primary { background:var(--accent); color:#fff; border-color:transparent; }
  main { max-width:1040px; margin:20px auto; padding:0 16px 60px; display:grid; gap:14px; }
  .card { background:var(--card); border:1px solid var(--border); border-radius:10px; padding:16px; display:grid; gap:10px; }
  .card.is-done { opacity:0.62; border-color:var(--done); }
  .row { display:flex; flex-wrap:wrap; gap:8px; align-items:center; justify-content:space-between; }
  .title { font-size:16px; font-weight:600; }
  .badge { font-size:11px; padding:2px 7px; border-radius:999px; border:1px solid var(--border); color:var(--muted); }
  .score { font-weight:600; color:var(--accent); }
  .stars { color:#eab308; letter-spacing:1px; }
  textarea { width:100%; min-height:76px; resize:vertical; padding:8px 10px; border-radius:6px; border:1px solid var(--border); background:var(--bg); color:var(--fg); font:inherit; }
  .actions { display:flex; flex-wrap:wrap; gap:8px; align-items:center; }
  a.btn { display:inline-block; text-decoration:none; padding:6px 10px; border-radius:6px; background:var(--accent); color:#fff; font-weight:500; }
  .gallery { display:flex; flex-wrap:wrap; gap:8px; }
  a.btn-secondary { display:inline-block; text-decoration:none; padding:6px 10px; border-radius:6px; border:1px solid var(--border); background:var(--card); color:var(--fg); }
  .thumb { width:136px; display:grid; gap:4px; font-size:11px; color:var(--muted); align-content:start; }
  .thumb img { width:136px; height:102px; object-fit:cover; border-radius:6px; border:1px solid var(--border); }
  .thumb button { font-size:11px; padding:2px 6px; justify-self:start; }
  .fav { color:#d97706; font-weight:600; }
  .toast { position:fixed; right:16px; bottom:16px; background:#18181b; color:#fff; padding:8px 12px; border-radius:8px; opacity:0; transition:opacity .15s; pointer-events:none; }
  .toast.show { opacity:1; }
</style>
</head>
<body>
<header>
  <div>
    <h1>Beli → Google Maps Review Helper (@{{.Username}})</h1>
    <div class="meta">Exported {{.ExportedAt}} · <span id="progress">0 / {{len .Places}}</span> submitted</div>
  </div>
  <div class="controls">
    <input id="q" type="search" placeholder="Search place or city...">
    <select id="cat">
      <option value="">All categories</option>
      {{range .Categories}}<option value="{{.}}">{{.}}</option>{{end}}
    </select>
    <select id="filter">
      <option value="pending" selected>Pending only</option>
      <option value="all">All places</option>
      <option value="done">Done only</option>
      <option value="notes">Has Beli notes</option>
      <option value="photos">Has photos</option>
      <option value="photos-only">Photos only (no notes)</option>
    </select>
    <button id="importProgressBtn" type="button">Load progress</button>
    <input id="importProgress" type="file" accept="application/json,.json" hidden>
    <button id="exportProgress" type="button">Save progress</button>
  </div>
</header>
<main id="list">
{{range .Places}}
<article class="card" data-id="{{.BusinessID}}" data-cat="{{.Category}}" data-notes="{{.HasNotes}}" data-photos="{{.HasPhotos}}" data-search="{{.Name}} {{.City}} {{.Country}} {{.Neighborhood}}">
  <div class="row">
    <div>
      <span class="title">{{.Name}}</span>
      <span class="badge">{{.Category}}</span>
      <span class="score">{{printf "%.1f" .Score}}/10</span>
      <span class="stars" title="Suggested Google Maps rating">{{.StarsLabel}}</span>
    </div>
    <label><input type="checkbox" class="done-toggle" data-id="{{.BusinessID}}"> Done</label>
  </div>
  <div class="meta">{{.LocationString}}{{if .LatestVisitDate}} · Last visited {{.LatestVisitDate}}{{end}}{{if .PlaceID}} · Place ID: <code>{{.PlaceID}}</code>{{end}}</div>
  <textarea class="draft" data-id="{{.BusinessID}}" placeholder="Write or edit your Google Maps review...">{{.SuggestedReviewText}}</textarea>
  <div class="actions">
    <a class="btn" href="{{.GoogleMapsURL}}" target="_blank" rel="noopener">Open Google Maps (Add Photos / Review)</a>
    {{if .GoogleMapsWriteReviewURL}}<a class="btn-secondary" href="{{.GoogleMapsWriteReviewURL}}" target="_blank" rel="noopener">Quick Rate</a>{{end}}
    <button type="button" class="copy-review" data-id="{{.BusinessID}}">Copy Review</button>
    {{if .AbsPhotoDir}}<button type="button" class="copy-path" data-path="{{.AbsPhotoDir}}">Copy Photo Folder ({{len .Photos}})</button>{{end}}
  </div>
  {{if .Photos}}
  <div class="gallery">
    {{range .Photos}}
    <div class="thumb">
      {{if .LocalPath}}<a href="{{.LocalPath}}" target="_blank"><img src="{{.LocalPath}}" loading="lazy" alt="{{.Description}}"></a>{{end}}
      <div>{{if .FavoriteDish}}<span class="fav">★ </span>{{end}}{{.Description}}</div>
      {{if .Description}}<button type="button" class="copy-caption" data-caption="{{.Description}}">Copy caption</button>{{end}}
    </div>
    {{end}}
  </div>
  {{end}}
</article>
{{end}}
</main>
<div id="toast" class="toast"></div>
<script>
const DONE_KEY = "beli_gmaps_done_v1";
const DRAFT_KEY = "beli_gmaps_draft_v1";
const SEED_DONE = {{.SeedDoneJSON}};
const done = new Set([...JSON.parse(localStorage.getItem(DONE_KEY) || "[]"), ...SEED_DONE]);
if (SEED_DONE.length > 0) localStorage.setItem(DONE_KEY, JSON.stringify([...done]));
const drafts = JSON.parse(localStorage.getItem(DRAFT_KEY) || "{}");
const toast = document.getElementById("toast");
function notify(msg) { toast.textContent = msg; toast.classList.add("show"); setTimeout(() => toast.classList.remove("show"), 1600); }
function updateProgress() {
  const total = document.querySelectorAll(".card").length;
  document.getElementById("progress").textContent = done.size + " / " + total;
}
function applyFilters() {
  const q = document.getElementById("q").value.trim().toLowerCase();
  const cat = document.getElementById("cat").value;
  const f = document.getElementById("filter").value;
  document.querySelectorAll(".card").forEach(el => {
    const id = Number(el.dataset.id);
    const isDone = done.has(id);
    el.classList.toggle("is-done", isDone);
    let show = true;
    if (q && !el.dataset.search.toLowerCase().includes(q)) show = false;
    if (cat && el.dataset.cat !== cat) show = false;
    if (f === "pending" && isDone) show = false;
    if (f === "done" && !isDone) show = false;
    if (f === "notes" && el.dataset.notes !== "true") show = false;
    if (f === "photos" && el.dataset.photos !== "true") show = false;
    if (f === "photos-only" && (el.dataset.notes === "true" || el.dataset.photos !== "true")) show = false;
    el.style.display = show ? "" : "none";
  });
}
document.querySelectorAll(".done-toggle").forEach(cb => {
  const id = Number(cb.dataset.id);
  cb.checked = done.has(id);
  cb.addEventListener("change", () => {
    if (cb.checked) done.add(id); else done.delete(id);
    localStorage.setItem(DONE_KEY, JSON.stringify([...done]));
    updateProgress();
    applyFilters();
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
    notify("Review copied to clipboard");
  });
});
document.querySelectorAll(".copy-path").forEach(btn => {
  btn.addEventListener("click", async () => {
    await navigator.clipboard.writeText(btn.dataset.path);
    notify("Photo folder path copied (press Cmd+Shift+G in Finder picker)");
  });
});
document.querySelectorAll(".copy-caption").forEach(btn => {
  btn.addEventListener("click", async () => {
    await navigator.clipboard.writeText(btn.dataset.caption);
    notify("Dish caption copied");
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
    notify("Invalid progress JSON");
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
