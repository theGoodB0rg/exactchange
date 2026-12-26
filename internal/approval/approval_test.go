package approval_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/theGoodB0rg/exactchange/internal/approval"
)

// This mirrors exactly what the Android app does — EC P-256, PKIX public key,
// ASN.1 DER signature over sha256(canonical), all base64 — proving the Go
// verifier accepts the formats the phone emits.
func signLikeTheApp(t *testing.T, key *ecdsa.PrivateKey, target, nonce string) (pubB64, tokenB64 string) {
	t.Helper()
	h := sha256.Sum256(approval.Canonical(target, nonce))
	der, err := ecdsa.SignASN1(rand.Reader, key, h[:])
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pkix), base64.StdEncoding.EncodeToString(der)
}

func TestVerifyRoundTrip(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	const target, nonce = "https://staging.example/webhook", "9f3a1c20"
	pubB64, token := signLikeTheApp(t, key, target, nonce)

	pub, err := approval.ParsePublicKey(pubB64)
	if err != nil {
		t.Fatal(err)
	}
	if !approval.Verify(pub, target, nonce, token) {
		t.Fatal("a genuine approval should verify")
	}
	// A changed nonce or target must fail — the approval is bound to both.
	if approval.Verify(pub, target, "tampered", token) {
		t.Error("a changed nonce must not verify")
	}
	if approval.Verify(pub, "https://evil/webhook", nonce, token) {
		t.Error("a changed target must not verify")
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	const target, nonce = "https://x/webhook", "abc123"
	_, token := signLikeTheApp(t, signer, target, nonce)

	otherPKIX, _ := x509.MarshalPKIXPublicKey(&other.PublicKey)
	pub, _ := approval.ParsePublicKey(base64.StdEncoding.EncodeToString(otherPKIX))
	if approval.Verify(pub, target, nonce, token) {
		t.Error("a token must not verify against a different device's key")
	}
}
