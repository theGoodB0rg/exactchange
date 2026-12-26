// Package mockbank is a deliberately-simple "merchant backend" that receives
// payment-success webhooks and credits a wallet — the kind of code every
// fintech writes. It ships in three modes so you can watch the same bug appear
// and then disappear:
//
//	naive  — credits on every delivery; never remembers a payment reference.
//	racy   — remembers references, but checks-then-credits in two steps, so two
//	         copies arriving together can both slip through (a race condition).
//	fixed  — checks and credits as one atomic step. Correct.
//
// The webhook is signed with HMAC-SHA512, mirroring how Paystack signs its
// webhooks (header x-paystack-signature). ExactChange verifies nothing here is
// magic: the signature proves the body wasn't tampered with — it does NOT make
// a replayed copy unique. That gap is the whole point of the tool.
package mockbank

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/money"
)

// Mode selects how carefully the server handles duplicate deliveries.
type Mode string

const (
	ModeNaive Mode = "naive"
	ModeRacy  Mode = "racy"
	ModeFixed Mode = "fixed"
)

// Server is an in-memory merchant backend. Safe for concurrent use.
type Server struct {
	mode   Mode
	secret []byte
	leaky  bool // when true, error responses spill internals (a second, separate bug)

	mu        sync.Mutex
	balances  map[string]money.Kobo
	processed map[string]bool // payment references already credited
}

// New builds a server in the given mode, verifying webhooks with secret.
func New(mode Mode, secret string) *Server {
	return &Server{
		mode:      mode,
		secret:    []byte(secret),
		balances:  map[string]money.Kobo{},
		processed: map[string]bool{},
	}
}

// SetLeaky toggles chatty error responses (stack traces, DB errors, config). It
// is independent of the credit mode: a server can be money-correct yet still
// leak internals on a bad request. Returns the server for chaining.
func (s *Server) SetLeaky(v bool) *Server { s.leaky = v; return s }

// webhook is the shape of a payment-success event, modelled on Paystack's.
type webhook struct {
	Event string `json:"event"`
	Data  struct {
		Reference string     `json:"reference"`
		Amount    money.Kobo `json:"amount"`
		Account   string     `json:"account"`
		Status    string     `json:"status"`
	} `json:"data"`
}

// Routes returns the HTTP handler: POST /webhook and GET /balance.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", s.handleWebhook)
	mux.HandleFunc("GET /balance", s.handleBalance)
	return mux
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}
	if !s.verify(r.Header.Get("X-Signature"), body) {
		if s.leaky {
			// BUG (information disclosure): the error path dumps internals —
			// a stack trace, the file that failed, and the expected signature.
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, s.leakySignatureError(body))
			return
		}
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	var ev webhook
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	// Only successful charges move money.
	if ev.Event != "charge.success" || ev.Data.Status != "success" {
		w.WriteHeader(http.StatusOK)
		return
	}
	// BUG (error-based SQLi): in leaky mode the reference is concatenated into a
	// query, so a quote breaks it and the driver error is returned to the caller.
	if s.leaky && strings.ContainsAny(ev.Data.Reference, `'"`) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, leakyQueryError(ev.Data.Reference))
		return
	}
	s.credit(ev)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok")
}

// credit is where the mode matters — the one function that is right or wrong.
func (s *Server) credit(ev webhook) {
	ref, acct, amt := ev.Data.Reference, ev.Data.Account, ev.Data.Amount

	switch s.mode {
	case ModeNaive:
		// BUG: the reference is never recorded, so every delivery is treated
		// as a brand-new payment. Two deliveries => credited twice.
		s.mu.Lock()
		s.balances[acct] += amt
		s.mu.Unlock()

	case ModeRacy:
		// BUG: check-then-act. The "have I seen this?" read and the credit are
		// two separate locked steps. Two copies arriving together both read
		// "unseen" before either writes, so both credit.
		s.mu.Lock()
		seen := s.processed[ref]
		s.mu.Unlock()
		if seen {
			return
		}
		time.Sleep(15 * time.Millisecond) // the window a real DB round-trip opens
		s.mu.Lock()
		s.balances[acct] += amt
		s.processed[ref] = true
		s.mu.Unlock()

	case ModeFixed:
		// CORRECT: check and credit under one lock. In a real database this is
		// a unique constraint on the reference, or SELECT ... FOR UPDATE.
		s.mu.Lock()
		if !s.processed[ref] {
			s.balances[acct] += amt
			s.processed[ref] = true
		}
		s.mu.Unlock()
	}
}

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	acct := r.URL.Query().Get("account")
	s.mu.Lock()
	bal := s.balances[acct]
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"account": acct,
		"amount":  int64(bal),
	})
}

// leakySignatureError is the verbose body a careless endpoint returns on a bad
// signature: a stack trace with internal file paths, a config dump that includes
// the signing secret, and the expected signature. Every line of this is a real
// disclosure pattern seen in the wild.
func (s *Server) leakySignatureError(body []byte) string {
	mac := hmac.New(sha512.New, s.secret)
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf(`{"error":"signature verification failed"}
panic: webhook signature mismatch
goroutine 42 [running]:
merchant/internal/webhook.verify(...)
	C:/app/internal/webhook/verify.go:42 +0x1a9
merchant/internal/webhook.Handle(...)
	C:/app/internal/webhook/handler.go:88 +0x2f4
config: {"signing_secret":%q,"db":"postgres://merchant@db/ledger"}
expected signature: %s
`, string(s.secret), expected)
}

// leakyQueryError is the body an endpoint returns when the reference was
// concatenated into SQL and a quote broke the query — classic error-based SQLi.
func leakyQueryError(ref string) string {
	return fmt.Sprintf(`{"error":"internal server error"}
pq: syntax error at or near "'"
query: SELECT id FROM credits WHERE reference='%s' LIMIT 1
	C:/app/internal/ledger/credit.go:57
`, ref)
}

// verify recomputes the HMAC-SHA512 of the raw body and compares it in constant
// time — the same check a real webhook receiver must do.
func (s *Server) verify(sig string, body []byte) bool {
	mac := hmac.New(sha512.New, s.secret)
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(sig), []byte(want))
}
