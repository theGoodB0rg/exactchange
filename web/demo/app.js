"use strict";

// ExactChange — browser demo. It simulates the payment endpoint client-side so
// anyone can try the checks with no setup. The verdicts match the real Go tool;
// here the "target" is a tiny in-page model instead of a real HTTP endpoint.

const $ = (s) => document.querySelector(s);
const AMOUNT = 50000; // ₦500.00 in kobo

function naira(kobo) {
  const neg = kobo < 0;
  kobo = Math.abs(kobo);
  return (neg ? "-" : "") + "₦" + Math.floor(kobo / 100).toLocaleString("en-NG") + "." + String(kobo % 100).padStart(2, "0");
}
function escapeHtml(s) {
  return (s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

// How many times the balance is credited for a money scenario, by target mode.
const CREDITS = {
  duplicate:  { naive: 2,  racy: 1,  fixed: 1 },  // same confirmation delivered twice
  concurrent: { naive: 20, racy: 20, fixed: 1 },  // 20 copies at the same instant
  replay:     { naive: 2,  racy: 1,  fixed: 1 },  // a captured copy replayed later
};

const SCENARIOS = [
  { group: "money", key: "duplicate",
    name: "Paid once, but the confirmation arrived twice",
    plain: "A customer pays once. The provider then delivers the success notification two times — real providers retry delivery until they get an acknowledgement.",
    expect: "credit the payment exactly once",
    why: "the handler credits on every delivery; it never records the payment reference, so the second copy looks like a new payment",
    fix: "record the reference and credit in one atomic step — a unique constraint on the reference, or check-and-credit inside a single DB transaction" },
  { group: "money", key: "concurrent",
    name: "Two confirmations raced each other",
    plain: "The same signed confirmation is delivered 20 times at the exact same moment. Code that checks \"seen this before?\" then credits in two steps can let several copies slip through together.",
    expect: "credit the payment exactly once, even under a burst",
    why: "check-then-credit is not atomic: concurrent copies all read \"not yet processed\" before any of them has written the record",
    fix: "make the check and the credit one atomic operation — a unique constraint, or a row lock held across both — so the database serialises the duplicates" },
  { group: "money", key: "replay",
    name: "An old receipt was replayed later",
    plain: "An attacker captures the signed confirmation of one real ₦500 payment and sends that exact copy again later. The signature still checks out — it only proves the body was not altered.",
    expect: "ignore the replay; the account was already credited once",
    why: "with no record of the reference, a replayed confirmation is indistinguishable from a brand-new payment and pays out again",
    fix: "idempotency by reference defeats replay for free; a signed body is authentic but not unique, so uniqueness must be enforced on the reference" },
  { group: "money", key: "forged",
    name: "Someone inflated the amount on a real receipt",
    plain: "An attacker takes a genuine ₦500 confirmation and edits the amount to ₦5,000,000 before sending it, without the signing secret.",
    expect: "reject the tampered confirmation and credit nothing",
    why: "the body is credited without checking that the signature still matches it — so any amount the attacker types is honoured",
    fix: "verify the HMAC signature over the raw body on every webhook, with a constant-time comparison, before reading a single field from it" },
  { group: "endpoint", key: "leaky",
    name: "The error message told me too much",
    plain: "A request is sent with a bad signature so it fails. A careful endpoint replies with a short, generic error; a chatty one spills a stack trace, internal file paths, or secrets.",
    expect: "reply with a short, generic error and no internals",
    why: "the error path returns debug detail to the caller — stack traces, file paths or secret material an attacker can use",
    fix: "return a generic message and a request id; log the detail server-side only. Never echo exceptions, queries or secrets to the client",
    evidence: "response contained the signing secret" },
  { group: "endpoint", key: "injection",
    name: "A crafted reference reached the database",
    plain: "A validly-signed confirmation is sent whose payment reference contains a SQL metacharacter. If the endpoint answers with a database error, the reference reached a query unsafely.",
    expect: "treat the reference as opaque data and never surface a DB error",
    why: "the reference is concatenated into SQL; a quote breaks the query and the driver's error is returned to the caller (error-based SQLi)",
    fix: "use parameterised queries / prepared statements for every value; never build SQL by string concatenation, and never return DB errors",
    evidence: "response leaked a database error: pq: syntax error at or near \"'\"" },
];

function evaluate(mode, leaky) {
  return SCENARIOS.map((s) => {
    if (s.group === "money") {
      if (s.key === "forged") return { ...s, has_money: true, paid: 0, credited: 0, expected: 0, pass: true };
      const credited = AMOUNT * CREDITS[s.key][mode];
      return { ...s, has_money: true, paid: AMOUNT, credited, expected: AMOUNT, pass: credited === AMOUNT };
    }
    // endpoint
    return { ...s, has_money: false, pass: !leaky, shown: leaky ? s.evidence : "" };
  });
}

function currentMode() {
  return document.querySelector('input[name="mode"]:checked').value;
}

function describe() {
  const mode = currentMode();
  const leaky = $("#leaky").checked;
  const names = { naive: "Naïve handler", racy: "Dedupes but not atomically", fixed: "Correct handler" };
  $("#chosen").textContent = `Testing: ${names[mode]}${leaky ? " + chatty error logs" : ""}.`;
}

function run() {
  const mode = currentMode();
  const leaky = $("#leaky").checked;
  const findings = evaluate(mode, leaky);
  const passed = findings.filter((f) => f.pass).length;
  const failed = findings.length - passed;

  $("#results").hidden = false;
  $("#tally").innerHTML =
    `<span class="pill pass">${passed} passed</span>` +
    `<span class="pill fail">${failed} failed</span>` +
    `<span class="pill">${findings.length} scenarios</span>`;

  const leak = findings.reduce((s, f) => s + (f.has_money && !f.pass ? f.credited - f.expected : 0), 0);
  const endpointFails = findings.filter((f) => !f.has_money && !f.pass).length;
  const hero = $("#hero");
  if (leak > 0) {
    hero.className = "hero leak";
    hero.innerHTML = `<div class="label">Money created out of nothing</div><div class="amount" id="count">₦0.00</div><div class="sub">across ${findings.filter((f) => f.has_money && !f.pass).length} money scenario(s) — what an attacker or a retry could mint</div>`;
    countUp($("#count"), leak);
  } else if (endpointFails > 0) {
    hero.className = "hero warn";
    hero.innerHTML = `<div class="label">Exact change — but the endpoint talks too much</div><div class="amount">!</div><div class="sub">no money leaked, but ${endpointFails} endpoint check(s) disclosed internals</div>`;
  } else {
    hero.className = "hero clean";
    hero.innerHTML = `<div class="label">Exact change</div><div class="amount">✓</div><div class="sub">every scenario passed — nothing minted, nothing leaked</div>`;
  }

  let group = "";
  $("#cards").innerHTML = findings.map((f) => {
    let head = "";
    if (f.group !== group) {
      group = f.group;
      head = `<h3 class="group-head">${group === "money" ? "Money — does the balance come out right?" : "Endpoint — does the webhook keep its secrets?"}</h3>`;
    }
    return head + card(f);
  }).join("");
}

function card(f) {
  const mark = f.pass ? "✓" : "✗";
  const cls = f.pass ? "pass" : "fail";
  let body = "";
  if (f.has_money) {
    body = `<div class="money"><div class="m"><span>Paid in</span><b>${naira(f.paid)}</b></div>` +
      `<div class="m"><span>Credited</span><b>${naira(f.credited)}</b></div>` +
      (!f.pass ? `<div class="m leak"><span>Out of nothing</span><b>${naira(f.credited - f.expected)}</b></div>` : "") + `</div>`;
  } else if (!f.pass && f.shown) {
    body = `<pre class="evidence">${escapeHtml(f.shown)}</pre>`;
  }
  let verdict, detail = "";
  if (f.pass) {
    verdict = `<p class="verdict pass">PASS — ${f.has_money ? "the balance matches what was paid." : "nothing sensitive was disclosed."}</p>`;
  } else {
    verdict = `<p class="verdict fail">FAIL — ${f.has_money ? "the balance does not match what was paid." : "the endpoint disclosed something it should not."}</p>`;
    detail = `<div class="detail"><p><b>Why:</b> ${escapeHtml(f.why)}</p><p><b>Fix:</b> ${escapeHtml(f.fix)}</p></div>`;
  }
  return `<div class="card ${cls}"><div class="name"><span class="mark">${mark}</span>${escapeHtml(f.name)}</div>` +
    `<p class="plain">${escapeHtml(f.plain)} A correct system should ${escapeHtml(f.expect)}.</p>${body}${verdict}${detail}</div>`;
}

function countUp(el, target) {
  const dur = 900, t0 = performance.now();
  (function step(now) {
    const p = Math.min(1, (now - t0) / dur);
    el.textContent = naira(Math.round(target * (1 - Math.pow(1 - p, 3))));
    if (p < 1) requestAnimationFrame(step);
  })(performance.now());
}

$("#run-btn").addEventListener("click", run);
document.querySelectorAll('input[name="mode"]').forEach((r) => r.addEventListener("change", describe));
$("#leaky").addEventListener("change", describe);
describe();
run(); // show a result immediately so the page is never empty
