package export

import (
	"io"
	"strconv"
	"strings"
)

// Static HTML shell segments for the Google Maps helper page, derived from

// templates/gmaps_helper.html. Dynamic content is rendered by static_helper.go.

const helperShell0 = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Beli → Google Maps · @`

const helperShell1 = `</title>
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
    <div class="prog-label num"><span><strong id="progress">0 / `

const helperShell2 = `</strong> done</span></div>
    <div class="meter" aria-hidden="true"><i id="progressBar"></i></div>
  </div>
  <div class="tools">
    <input id="q" class="field" type="search" placeholder="Search places or cities" aria-label="Search places or cities">
    <select id="cat" class="field" aria-label="Category">
      <option value="">All categories</option>
      `

const helperShell3 = `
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
`

const helperShell4 = `
<p id="empty" class="empty" hidden><strong>Nothing to show</strong>Try another filter or search.</p>
</main>
<footer>Exported for @`

const helperShell5 = ` · <span class="num">`

const helperShell6 = `</span> · Progress is saved in this browser</footer>
<div id="toast" class="toast" role="status" aria-live="polite"></div>
<script>
const DONE_KEY = "beli_gmaps_done_v1";
const DRAFT_KEY = "beli_gmaps_draft_v1";
const SEED_DONE = `

const helperShell7 = `;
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
`

// htmlEscaper matches html/template's replacement set for text and attribute
// contexts (& < > " '), so the static renderer emits byte-equivalent escaping.
var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	"\"", "&#34;",
	"'", "&#39;",
)

func escHTML(sb *strings.Builder, s string) {
	_, _ = htmlEscaper.WriteString(sb, s)
}

func escAttr(sb *strings.Builder, s string) {
	_, _ = htmlEscaper.WriteString(sb, s)
}

func writeInt(sb *strings.Builder, n int) {
	sb.WriteString(strconv.Itoa(n))
}

func writeBool(sb *strings.Builder, v bool) {
	if v {
		sb.WriteString("true")
	} else {
		sb.WriteString("false")
	}
}

func writeScore1f(sb *strings.Builder, f float64) {
	sb.WriteString(strconv.FormatFloat(f, 'f', 1, 64))
}

// renderHelperHTMLStatic writes the helper page as a static shell plus
// per-card strings.Builder rendering, replacing reflection-heavy html/template
// execution. Output structure and escaping match the template exactly.
func renderHelperHTMLStatic(w io.Writer, data *helperViewData) error {
	var sb strings.Builder
	est := len(helperShell0) + len(helperShell1) + len(helperShell2) + len(helperShell3) +
		len(helperShell4) + len(helperShell5) + len(helperShell6) + len(helperShell7) + 2048*len(data.Places)
	sb.Grow(est)

	sb.WriteString(helperShell0)
	escHTML(&sb, data.Username)
	sb.WriteString(helperShell1)
	writeInt(&sb, len(data.Places))
	sb.WriteString(helperShell2)
	for _, cat := range data.Categories {
		sb.WriteString(`<option value="`)
		escAttr(&sb, cat)
		sb.WriteString(`">`)
		escHTML(&sb, categoryLabel(cat))
		sb.WriteString(`</option>`)
	}
	sb.WriteString(helperShell3)
	for i := range data.Places {
		renderHelperCard(&sb, &data.Places[i])
	}
	sb.WriteString(helperShell4)
	escHTML(&sb, data.Username)
	sb.WriteString(helperShell5)
	escHTML(&sb, data.ExportedAt)
	sb.WriteString(helperShell6)
	sb.WriteString(data.SeedDoneJSON)
	sb.WriteString(helperShell7)

	_, err := io.WriteString(w, sb.String())
	return err
}

func renderHelperCard(sb *strings.Builder, p *helperPlaceView) {
	id := strconv.Itoa(p.BusinessID)
	sb.WriteString("\n")
	sb.WriteString(`<article class="card" data-id="`)
	sb.WriteString(id)
	sb.WriteString(`" data-cat="`)
	escAttr(sb, p.Category)
	sb.WriteString(`" data-notes="`)
	writeBool(sb, p.HasNotes)
	sb.WriteString(`" data-photos="`)
	writeBool(sb, p.HasPhotos)
	sb.WriteString(`" data-search="`)
	escAttr(sb, p.Name)
	sb.WriteByte(' ')
	escAttr(sb, p.City)
	sb.WriteByte(' ')
	escAttr(sb, p.Country)
	sb.WriteByte(' ')
	escAttr(sb, p.Neighborhood)
	sb.WriteString(`">
  <div class="head">
    <div class="score tier-`)
	sb.WriteString(p.ScoreTier)
	sb.WriteString(`" style="--s:`)
	writeScore1f(sb, p.Score)
	sb.WriteString(`" title="Beli score"><span>`)
	writeScore1f(sb, p.Score)
	sb.WriteString(`</span></div>
    <div class="info">
      <h2 class="title">`)
	escHTML(sb, p.Name)
	sb.WriteString(`</h2>
      <p class="sub">`)
	if p.LocationString != "" {
		escHTML(sb, p.LocationString)
		sb.WriteString(` · `)
	}
	escHTML(sb, categoryLabel(p.Category))
	sb.WriteString(`</p>
      <p class="sub2"><span class="stars" role="img" aria-label="Suggested Google rating: `)
	writeInt(sb, p.SuggestedStars)
	sb.WriteString(` of 5" title="Suggested Google rating: `)
	writeInt(sb, p.SuggestedStars)
	sb.WriteString(` of 5">`)
	sb.WriteString(p.StarsOn)
	sb.WriteString(`<span class="off">`)
	sb.WriteString(p.StarsOff)
	sb.WriteString(`</span></span>`)
	if p.LatestVisitDate != "" {
		sb.WriteString(`<span class="num">Visited `)
		escHTML(sb, p.LatestVisitDate)
		sb.WriteString(`</span>`)
	}
	sb.WriteString(`</p>
    </div>
    <label class="done"><input type="checkbox" class="done-toggle" data-id="`)
	sb.WriteString(id)
	sb.WriteString(`"><span class="check" aria-hidden="true"><svg viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-6.5"/></svg></span>Done</label>
  </div>
  <textarea class="draft" data-id="`)
	sb.WriteString(id)
	sb.WriteString(`" rows="2" aria-label="Review for `)
	escAttr(sb, p.Name)
	sb.WriteString(`" placeholder="Write your Google Maps review">`)
	escHTML(sb, p.SuggestedReviewText)
	sb.WriteString(`</textarea>
  <div class="actions">
    <a class="btn primary" href="`)
	escAttr(sb, p.GoogleMapsURL)
	sb.WriteString(`" target="_blank" rel="noopener">Add Photos / Review</a>
    `)
	if p.GoogleMapsWriteReviewURL != "" {
		sb.WriteString(`<a class="btn" href="`)
		escAttr(sb, p.GoogleMapsWriteReviewURL)
		sb.WriteString(`" target="_blank" rel="noopener">Quick Rate</a>`)
	}
	sb.WriteString(`
    <button type="button" class="btn quiet copy-review" data-id="`)
	sb.WriteString(id)
	sb.WriteString(`">Copy Review</button>
    `)
	if p.AbsPhotoDir != "" {
		sb.WriteString(`<button type="button" class="btn quiet copy-path" data-path="`)
		escAttr(sb, p.AbsPhotoDir)
		sb.WriteString(`"><span>Copy <span class="wide">Photo </span>Folder</span><span class="num">(`)
		writeInt(sb, len(p.Photos))
		sb.WriteString(`)</span></button>`)
	}
	sb.WriteString(`
  </div>
  `)
	if len(p.Photos) > 0 {
		sb.WriteString(`
  <div class="gallery">
    `)
		for i := range p.Photos {
			renderHelperPhoto(sb, &p.Photos[i])
		}
		sb.WriteString(`
  </div>
  `)
	}
	sb.WriteString(`
</article>
`)
}

func renderHelperPhoto(sb *strings.Builder, ph *PhotoExport) {
	sb.WriteString(`
    <figure class="thumb" style="margin:0">
      `)
	if ph.LocalPath != "" {
		sb.WriteString(`<a href="`)
		escAttr(sb, ph.LocalPath)
		sb.WriteString(`" target="_blank"><img src="`)
		escAttr(sb, ph.LocalPath)
		sb.WriteString(`" loading="lazy" alt="`)
		escAttr(sb, ph.Description)
		sb.WriteString(`"></a>`)
	}
	sb.WriteString(`
      `)
	if ph.Description != "" {
		sb.WriteString(`<figcaption class="cap">`)
		if ph.FavoriteDish {
			sb.WriteString(`<b class="fav" title="Favorite dish" aria-label="Favorite dish">★</b>`)
		}
		sb.WriteString(`<span>`)
		escHTML(sb, ph.Description)
		sb.WriteString(`</span><button type="button" class="copy-caption" data-caption="`)
		escAttr(sb, ph.Description)
		sb.WriteString(`" aria-label="Copy caption" title="Copy caption"><svg viewBox="0 0 16 16" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="2"/><path d="M10.5 3.5v-.5a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 3v5A1.5 1.5 0 0 0 4 9.5h.5"/></svg></button></figcaption>`)
	}
	sb.WriteString(`
    </figure>
    `)
}
