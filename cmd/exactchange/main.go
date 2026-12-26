// Command exactchange tests whether a payment endpoint gives exact change:
// after a realistic bit of trouble (a confirmation delivered twice, a burst of
// copies racing, an old receipt replayed, a tampered amount), does the balance
// equal what was actually paid in?
//
//	exactchange -target http://127.0.0.1:8080 -secret test-secret
//	exactchange -target ... -format markdown > report.md
//	exactchange -target ... -format html     > report.html
//
// It exits non-zero when any scenario fails, so it fails a CI build.
// Point it only at systems you own or are authorised to test.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/report"
	"github.com/theGoodB0rg/exactchange/internal/scenario"
)

func main() {
	target := flag.String("target", "http://127.0.0.1:8080", "payment endpoint to test")
	secret := flag.String("secret", "test-secret", "shared HMAC secret for signing webhooks")
	format := flag.String("format", "text", "output: text | markdown | html | json")
	noColor := flag.Bool("no-color", false, "disable coloured text output")
	flag.Parse()

	client := scenario.NewClient(*target, *secret)
	started := time.Now()
	results := scenario.RunAll(client)
	run := report.FromResults(*target, started, results)

	switch *format {
	case "text":
		report.Text(os.Stdout, run, !*noColor)
	case "markdown", "md":
		report.Markdown(os.Stdout, run)
	case "html":
		if err := report.HTML(os.Stdout, run); err != nil {
			fail(err)
		}
	case "json":
		if err := report.JSON(os.Stdout, run); err != nil {
			fail(err)
		}
	default:
		fail(fmt.Errorf("unknown -format %q (want text, markdown, html or json)", *format))
	}

	if !run.OK() {
		os.Exit(1) // money can leak — fail the build
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "exactchange:", err)
	os.Exit(2)
}
