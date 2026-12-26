// Command mockbank runs a deliberately-simple merchant backend to test against,
// entirely on your own machine. It is a practice target for ExactChange — never
// a real payment system.
//
//	mockbank -mode naive    # the common bug: credits every delivery
//	mockbank -mode racy     # dedupes, but not atomically (loses the race)
//	mockbank -mode fixed    # correct: credits exactly once
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/theGoodB0rg/exactchange/internal/mockbank"
)

func main() {
	mode := flag.String("mode", "naive", "handler correctness: naive | racy | fixed")
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on (loopback only)")
	secret := flag.String("secret", "test-secret", "shared HMAC secret for webhook signatures")
	leaky := flag.Bool("leaky", false, "also leak internals (stack traces, DB errors, the secret) on bad requests")
	flag.Parse()

	srv := mockbank.New(mockbank.Mode(*mode), *secret).SetLeaky(*leaky)
	log.Printf("mockbank: listening on http://%s  (mode=%q)", *addr, *mode)
	log.Printf("mockbank: POST /webhook  ·  GET /balance?account=ID")
	if err := http.ListenAndServe(*addr, srv.Routes()); err != nil {
		log.Fatal(err)
	}
}
