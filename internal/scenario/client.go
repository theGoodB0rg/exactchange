// Package scenario drives a payment endpoint the way a flaky network or an
// attacker would, then reads the resulting balance to see whether money was
// created out of nothing.
//
// The client talks plain HTTP and signs exactly like a real payment provider,
// so a scenario written against the bundled mockbank also runs, unchanged,
// against any real staging endpoint that speaks the same shape.
package scenario

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/theGoodB0rg/exactchange/internal/money"
)

// Client sends signed webhooks to a target and reads account balances from it.
type Client struct {
	BaseURL string
	Secret  string
	HTTP    *http.Client
}

// NewClient returns a Client with a sane timeout and connection reuse.
func NewClient(baseURL, secret string) *Client {
	return &Client{
		BaseURL: baseURL,
		Secret:  secret,
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 64,
				MaxConnsPerHost:     64,
			},
		},
	}
}

// event builds the JSON body of a charge.success webhook.
func event(ref string, amount money.Kobo, account string) []byte {
	b, _ := json.Marshal(map[string]any{
		"event": "charge.success",
		"data": map[string]any{
			"reference": ref,
			"amount":    int64(amount),
			"account":   account,
			"status":    "success",
		},
	})
	return b
}

// sign computes the HMAC-SHA512 a real provider would send with the body.
func (c *Client) sign(body []byte) string {
	mac := hmac.New(sha512.New, []byte(c.Secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Sign exposes the signing helper so scenarios can forge or re-sign bodies.
func (c *Client) Sign(body []byte) string { return c.sign(body) }

// Event exposes the canonical body builder for scenarios that tamper with it.
func (c *Client) Event(ref string, amount money.Kobo, account string) []byte {
	return event(ref, amount, account)
}

// SendWebhook delivers one correctly-signed charge.success event and returns the
// HTTP status. Deliver the same (ref, amount, account) twice to simulate a
// provider that retried, or an attacker replaying a captured copy.
func (c *Client) SendWebhook(ref string, amount money.Kobo, account string) (int, error) {
	body := event(ref, amount, account)
	status, _, err := c.do(body, c.sign(body))
	return status, err
}

// SendRaw delivers a chosen body with a chosen signature, for tampering and
// forgery scenarios.
func (c *Client) SendRaw(body []byte, signature string) (int, error) {
	status, _, err := c.do(body, signature)
	return status, err
}

// SendProbe delivers a body and returns the response status and body text, for
// endpoint scenarios that inspect what the server says back (error leakage).
func (c *Client) SendProbe(body []byte, signature string) (int, string, error) {
	return c.do(body, signature)
}

// do performs one webhook POST and returns the status and a capped copy of the
// response body.
func (c *Client) do(body []byte, signature string) (int, string, error) {
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/webhook", bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature", signature)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10)) // cap at 8 KiB
	return resp.StatusCode, string(b), nil
}

// Burst delivers n copies of the same signed event as close to simultaneously
// as the machine allows: every goroutine is built first and blocks on one
// release channel, so they fire together and open the race window wide. This is
// the software equivalent of the HTTP single-packet attack.
func (c *Client) Burst(n int, ref string, amount money.Kobo, account string) error {
	body := event(ref, amount, account)
	sig := c.sign(body)

	var wg sync.WaitGroup
	release := make(chan struct{})
	errs := make(chan error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-release // all goroutines wait here, then go at once
			if _, _, err := c.do(body, sig); err != nil {
				errs <- err
			}
		}()
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// Balance reads the current balance of an account.
func (c *Client) Balance(account string) (money.Kobo, error) {
	resp, err := c.HTTP.Get(fmt.Sprintf("%s/balance?account=%s", c.BaseURL, account))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var out struct {
		Amount int64 `json:"amount"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	return money.Kobo(out.Amount), nil
}

// NewAccount returns a unique account id so each scenario starts from zero and
// never sees another scenario's money.
func NewAccount(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(b[:]))
}

// NewRef returns a unique payment reference.
func NewRef() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "REF-" + hex.EncodeToString(b[:])
}
