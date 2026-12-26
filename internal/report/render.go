package report

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
)

// ---- terminal ----

type palette struct{ reset, red, green, dim, bold string }

func colors(on bool) palette {
	if !on {
		return palette{}
	}
	return palette{"\033[0m", "\033[31m", "\033[32m", "\033[2m", "\033[1m"}
}

// Text writes the human terminal report. Set color=false for logs and CI.
func Text(w io.Writer, run Run, color bool) {
	c := colors(color)
	fmt.Fprintf(w, "\n%sExactChange%s %s— does your checkout give exact change?%s\n", c.bold, c.reset, c.dim, c.reset)
	fmt.Fprintf(w, "%sTarget: %s%s\n", c.dim, run.Target, c.reset)

	var group string
	for _, f := range run.Findings {
		if f.Group != group {
			group = f.Group
			fmt.Fprintf(w, "\n%s%s── %s ──%s\n", c.bold, c.dim, groupTitle(group), c.reset)
		}
		fmt.Fprintf(w, "\n%s▶ %s%s\n", c.bold, f.Name, c.reset)
		fmt.Fprintf(w, "  %s%s%s\n", c.dim, f.Plain, c.reset)
		fmt.Fprintf(w, "  %sA correct system should: %s.%s\n\n", c.dim, f.Expect, c.reset)

		switch {
		case f.Error != "":
			fmt.Fprintf(w, "  %s✗ could not run: %s%s\n", c.red, f.Error, c.reset)
		case f.HasMoney:
			textMoney(w, c, f)
		default:
			textEndpoint(w, c, f)
		}
	}

	fmt.Fprintf(w, "\n%d scenario(s): %s%d passed%s, %s%d failed%s\n\n",
		run.Total, c.green, run.Passed, c.reset, c.red, run.Failed, c.reset)
}

func textMoney(w io.Writer, c palette, f Finding) {
	fmt.Fprintf(w, "  Paid in:   %s\n", f.PaidInStr)
	if f.Pass {
		fmt.Fprintf(w, "  Credited:  %s   %s✓%s\n", f.CreditedStr, c.green, c.reset)
		fmt.Fprintf(w, "  %sVERDICT: PASS — the balance matches what was paid.%s\n", c.green, c.reset)
		return
	}
	fmt.Fprintf(w, "  Credited:  %s   %s✗%s\n", f.CreditedStr, c.red, c.reset)
	fmt.Fprintf(w, "  Leak:      %s%s created out of nothing%s\n", c.red, f.LeakStr, c.reset)
	fmt.Fprintf(w, "  %s%sVERDICT: FAIL — the balance does not match what was paid.%s\n", c.red, c.bold, c.reset)
	fmt.Fprintf(w, "  %sWhy: %s%s\n", c.dim, f.Why, c.reset)
	fmt.Fprintf(w, "  %sFix: %s%s\n", c.dim, f.Fix, c.reset)
}

func textEndpoint(w io.Writer, c palette, f Finding) {
	if f.Pass {
		fmt.Fprintf(w, "  %sVERDICT: PASS — nothing sensitive was disclosed.%s\n", c.green, c.reset)
		return
	}
	fmt.Fprintf(w, "  %sLeaked:    %s%s\n", c.red, f.Evidence, c.reset)
	fmt.Fprintf(w, "  %s%sVERDICT: FAIL — the endpoint disclosed something it should not.%s\n", c.red, c.bold, c.reset)
	fmt.Fprintf(w, "  %sWhy: %s%s\n", c.dim, f.Why, c.reset)
	fmt.Fprintf(w, "  %sFix: %s%s\n", c.dim, f.Fix, c.reset)
}

func groupTitle(g string) string {
	switch g {
	case "money":
		return "MONEY: does the balance come out right?"
	case "endpoint":
		return "ENDPOINT: does the webhook keep its secrets?"
	default:
		return strings.ToUpper(g)
	}
}

// ---- JSON ----

// JSON writes the machine-readable report (good as a CI artifact).
func JSON(w io.Writer, run Run) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(run)
}

// ---- Markdown ----

// Markdown writes a report that reads well in a PR or a GitHub issue.
func Markdown(w io.Writer, run Run) {
	fmt.Fprintf(w, "# ExactChange report\n\n")
	fmt.Fprintf(w, "**Target:** `%s`  \n", run.Target)
	fmt.Fprintf(w, "**When:** %s  \n", run.StartedAt.Format("2006-01-02 15:04 MST"))
	fmt.Fprintf(w, "**Result:** %d passed, %d failed of %d\n\n", run.Passed, run.Failed, run.Total)

	fmt.Fprintf(w, "| Scenario | Observed | Verdict |\n|---|---|---|\n")
	for _, f := range run.Findings {
		verdict := "✅ PASS"
		if !f.Pass {
			verdict = "❌ FAIL"
		}
		observed := fmt.Sprintf("paid %s, credited %s", f.PaidInStr, f.CreditedStr)
		if !f.HasMoney {
			observed = "no disclosure"
			if !f.Pass {
				observed = oneline(f.Evidence)
			}
		}
		fmt.Fprintf(w, "| %s | %s | %s |\n", f.Name, observed, verdict)
	}
	fmt.Fprintln(w)

	for _, f := range run.Findings {
		if f.Pass {
			continue
		}
		fmt.Fprintf(w, "## ❌ %s\n\n%s\n\n", f.Name, oneline(f.Plain))
		if f.HasMoney {
			fmt.Fprintf(w, "- **Paid in:** %s\n- **Credited:** %s\n- **Created out of nothing:** %s\n\n",
				f.PaidInStr, f.CreditedStr, f.LeakStr)
		} else {
			fmt.Fprintf(w, "- **Leaked:** %s\n\n", oneline(f.Evidence))
		}
		fmt.Fprintf(w, "**Why:** %s\n\n**Fix:** %s\n\n", oneline(f.Why), oneline(f.Fix))
	}
}

func oneline(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// ---- HTML (standalone printable report) ----

var htmlTmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"oneline": oneline,
}).Parse(reportHTML))

// HTML writes a self-contained, printable report page.
func HTML(w io.Writer, run Run) error {
	return htmlTmpl.Execute(w, run)
}

const reportHTML = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>ExactChange report — {{.Target}}</title>
<style>
 :root{--bg:#0f1115;--card:#171a21;--line:#262b36;--dim:#9aa4b2;--green:#2ecc71;--red:#ff5b5b;--ink:#e8edf4}
 *{box-sizing:border-box} body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.5 system-ui,Segoe UI,Roboto,sans-serif;padding:32px}
 .wrap{max-width:820px;margin:0 auto}
 h1{font-size:22px;margin:0 0 4px} .sub{color:var(--dim);margin:0 0 20px}
 h2.group{font-size:13px;letter-spacing:.1em;text-transform:uppercase;color:var(--dim);margin:26px 0 10px;border-bottom:1px solid var(--line);padding-bottom:6px}
 .tally{display:flex;gap:10px;margin:0 0 8px;flex-wrap:wrap}
 .pill{padding:6px 12px;border-radius:999px;border:1px solid var(--line);font-weight:600;font-size:14px}
 .pill.pass{color:var(--green)} .pill.fail{color:var(--red)}
 .card{background:var(--card);border:1px solid var(--line);border-left-width:4px;border-radius:12px;padding:18px 20px;margin:0 0 14px}
 .card.pass{border-left-color:var(--green)} .card.fail{border-left-color:var(--red)}
 .name{font-weight:700;font-size:17px;margin:0 0 6px} .plain{color:var(--dim);margin:0 0 14px}
 .money{display:flex;gap:28px;flex-wrap:wrap;margin:0 0 10px}
 .money b{display:block;font-size:20px} .money span{color:var(--dim);font-size:13px}
 .verdict{font-weight:700;margin:6px 0} .verdict.pass{color:var(--green)} .verdict.fail{color:var(--red)}
 .leak{color:var(--red);font-weight:600}
 .evidence{font-family:ui-monospace,Consolas,monospace;font-size:13px;background:#0c0e13;border:1px solid var(--line);border-radius:8px;padding:10px 12px;color:#ffcdcd;overflow-x:auto;margin:0 0 10px}
 .detail{border-top:1px solid var(--line);margin-top:12px;padding-top:12px;color:var(--dim);font-size:14px}
 .detail b{color:var(--ink)}
 footer{color:var(--dim);font-size:13px;margin-top:24px}
 @media print{body{background:#fff;color:#111}.card,.pill{border-color:#ddd}.card{background:#fff}.plain,.sub,.money span,.detail{color:#555}.evidence{background:#f5f5f5;color:#900}}
</style></head><body><div class="wrap">
 <h1>ExactChange report</h1>
 <p class="sub">Does your checkout give exact change? &middot; target <code>{{.Target}}</code> &middot; {{.StartedAt.Format "2006-01-02 15:04 MST"}} &middot; {{.Tool}} {{.Version}}</p>
 <div class="tally">
   <span class="pill pass">{{.Passed}} passed</span>
   <span class="pill fail">{{.Failed}} failed</span>
   <span class="pill">{{.Total}} scenarios</span>
 </div>
 {{$group := ""}}
 {{range .Findings}}
 {{if ne .Group $group}}{{$group = .Group}}<h2 class="group">{{if eq .Group "money"}}Money — does the balance come out right?{{else}}Endpoint — does the webhook keep its secrets?{{end}}</h2>{{end}}
 <div class="card {{if .Pass}}pass{{else}}fail{{end}}">
   <p class="name">{{.Name}}</p>
   <p class="plain">{{oneline .Plain}} A correct system should {{.Expect}}.</p>
   {{if .HasMoney}}
   <div class="money">
     <div><span>Paid in</span><b>{{.PaidInStr}}</b></div>
     <div><span>Credited</span><b>{{.CreditedStr}}</b></div>
     {{if not .Pass}}<div><span>Created out of nothing</span><b class="leak">{{.LeakStr}}</b></div>{{end}}
   </div>
   {{else if and (not .Pass) .Evidence}}<div class="evidence">{{.Evidence}}</div>{{end}}
   {{if .Error}}<p class="verdict fail">COULD NOT RUN: {{.Error}}</p>
   {{else if .Pass}}<p class="verdict pass">PASS — {{if .HasMoney}}the balance matches what was paid{{else}}nothing sensitive was disclosed{{end}}.</p>
   {{else}}<p class="verdict fail">FAIL — {{if .HasMoney}}the balance does not match what was paid{{else}}the endpoint disclosed something it should not{{end}}.</p>
     <div class="detail"><p><b>Why:</b> {{oneline .Why}}</p><p><b>Fix:</b> {{oneline .Fix}}</p></div>
   {{end}}
 </div>
 {{end}}
 <footer>Generated by {{.Tool}} {{.Version}}. Test only systems you own or are authorised to test.</footer>
</div></body></html>`
