"use strict";

// ExactChange dashboard — vanilla JS. One job: show, in plain money, whether a
// payment endpoint gives exact change. Every number on screen is kobo from the
// API, formatted here; the server is the single source of truth for verdicts.

const $ = (sel) => document.querySelector(sel);

// ₦ formatter: kobo (integer) -> "₦1,234.56"
function naira(kobo) {
  const neg = kobo < 0;
  kobo = Math.abs(kobo);
  const whole = Math.floor(kobo / 100).toLocaleString("en-NG");
  const cents = String(kobo % 100).padStart(2, "0");
  return (neg ? "-" : "") + "₦" + whole + "." + cents;
}

function when(iso) {
  const d = new Date(iso);
  return d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

async function api(path, opts) {
  const res = await fetch(path, opts);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

// ---- run ----

$("#run-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const btn = $("#run-btn");
  const target = $("#target").value.trim();
  const secret = $("#secret").value;
  btn.disabled = true;
  btn.innerHTML = '<span class="spinner"></span>Running…';
  try {
    const run = await api("/api/runs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target, secret }),
    });
    renderRun(run);
    loadHistory();
  } catch (err) {
    renderError(err.message);
  } finally {
    btn.disabled = false;
    btn.textContent = "Run tests";
  }
});

function renderError(msg) {
  const r = $("#results");
  r.hidden = false;
  $("#tally").innerHTML = `<span class="pill fail">Could not run</span>`;
  $("#exports").innerHTML = "";
  $("#hero").className = "hero leak";
  $("#hero").innerHTML = `<div class="label">Error</div><div class="sub" style="margin-top:8px">${escape(msg)}</div>`;
  $("#cards").innerHTML = "";
}

function renderRun(run) {
  const r = $("#results");
  r.hidden = false;

  $("#tally").innerHTML =
    `<span class="pill pass">${run.passed} passed</span>` +
    `<span class="pill fail">${run.failed} failed</span>` +
    `<span class="pill">${run.total} scenarios</span>`;

  $("#exports").innerHTML =
    `<a href="/api/runs/${run.id}/report?format=html" target="_blank" rel="noopener">Open report</a>` +
    `<a href="/api/runs/${run.id}/report?format=markdown">Markdown</a>` +
    `<a href="/api/runs/${run.id}/report?format=json">JSON</a>`;

  const leak = run.findings.reduce((s, f) => s + (f.pass ? 0 : Math.max(0, f.leak_kobo)), 0);
  const hero = $("#hero");
  if (leak > 0) {
    hero.className = "hero leak";
    hero.innerHTML =
      `<div class="label">Money created out of nothing</div>` +
      `<div class="amount" id="count">₦0.00</div>` +
      `<div class="sub">across ${run.failed} failing scenario(s) — this is what an attacker or a retry could mint</div>`;
    countUp($("#count"), leak);
  } else {
    hero.className = "hero clean";
    hero.innerHTML =
      `<div class="label">Exact change</div>` +
      `<div class="amount">✓</div>` +
      `<div class="sub">every scenario credited exactly what was paid</div>`;
  }

  $("#cards").innerHTML = run.findings.map(card).join("");
}

function card(f) {
  const mark = f.error ? "⚠️" : f.pass ? "✓" : "✗";
  const cls = f.pass && !f.error ? "pass" : "fail";
  const money =
    `<div class="m"><span>Paid in</span><b>${f.paid_in}</b></div>` +
    `<div class="m"><span>Credited</span><b>${f.credited}</b></div>` +
    (!f.pass && !f.error ? `<div class="m leak"><span>Out of nothing</span><b>${f.leak}</b></div>` : "");

  let verdict, detail = "";
  if (f.error) {
    verdict = `<p class="verdict fail">COULD NOT RUN — ${escape(f.error)}</p>`;
  } else if (f.pass) {
    verdict = `<p class="verdict pass">PASS — the balance matches what was paid.</p>`;
  } else {
    verdict = `<p class="verdict fail">FAIL — the balance does not match what was paid.</p>`;
    detail = `<div class="detail"><p><b>Why:</b> ${escape(oneline(f.why))}</p><p><b>Fix:</b> ${escape(oneline(f.fix))}</p></div>`;
  }

  return `<div class="card ${cls}">
    <div class="name"><span class="mark">${mark}</span>${escape(f.name)}</div>
    <p class="plain">${escape(oneline(f.plain))} A correct system should ${escape(f.expect)}.</p>
    <div class="money">${money}</div>
    ${verdict}${detail}
  </div>`;
}

function countUp(el, target) {
  const dur = 900, t0 = performance.now();
  function step(now) {
    const p = Math.min(1, (now - t0) / dur);
    const eased = 1 - Math.pow(1 - p, 3);
    el.textContent = naira(Math.round(target * eased));
    if (p < 1) requestAnimationFrame(step);
  }
  requestAnimationFrame(step);
}

// ---- history ----

async function loadHistory() {
  try {
    const runs = await api("/api/runs");
    const ul = $("#history");
    if (!runs.length) {
      ul.innerHTML = `<li class="muted">No runs yet.</li>`;
      return;
    }
    ul.innerHTML = runs
      .map(
        (s) => `<li class="run-item" data-id="${s.id}">
          <div><div>${escape(s.target)}</div><div class="meta">${when(s.started_at)}</div></div>
          <div class="badge ${s.failed ? "fail" : "pass"}">${s.failed ? s.failed + " failed" : "all pass"}</div>
        </li>`
      )
      .join("");
    ul.querySelectorAll(".run-item").forEach((li) =>
      li.addEventListener("click", () => openRun(li.dataset.id))
    );
  } catch (_) {
    /* history is best-effort */
  }
}

async function openRun(id) {
  try {
    const run = await api(`/api/runs/${id}`);
    renderRun(run);
    window.scrollTo({ top: $("#results").offsetTop - 20, behavior: "smooth" });
  } catch (err) {
    renderError(err.message);
  }
}

// ---- helpers ----

function oneline(s) {
  return (s || "").replace(/\s+/g, " ").trim();
}
function escape(s) {
  return (s || "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])
  );
}

loadHistory();
