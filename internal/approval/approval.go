// Package approval verifies hardware-backed run approvals produced by the
// ExactChange Android companion (see android/). The phone signs a canonical
// approval string with a non-exportable EC P-256 key held in the Android
// Keystore; this package verifies that signature against the phone's public key.
//
// The formats are deliberately the standard ones so the two languages agree
// byte-for-byte:
//   - public key: X.509 SubjectPublicKeyInfo (what Android's KeyStore exports),
//     base64 — parsed here with crypto/x509.ParsePKIXPublicKey.
//   - signature: ASN.1 DER ECDSA (what Java's "SHA256withECDSA" produces),
//     base64 — verified here with ecdsa.VerifyASN1.
//   - message: sha256 of Canonical(target, nonce).
package approval

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
)

// sep is the unit separator (U+001F) used between fields in the canonical
// string, matching Approver.canonical in the Android app.
const sep = "\x1f"

// Canonical is the exact message the phone signs and the server reconstructs.
func Canonical(target, nonce string) []byte {
	return []byte("exactchange.approve" + sep + target + sep + nonce)
}

// ParsePublicKey decodes a base64 X.509 (PKIX) EC public key, as the Android app
// shows it during pairing.
func ParsePublicKey(b64 string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not EC")
	}
	return ec, nil
}

// Verify reports whether tokenB64 is a valid approval of (target, nonce) from
// the holder of pub. It is the check a server runs before allowing a run.
func Verify(pub *ecdsa.PublicKey, target, nonce, tokenB64 string) bool {
	sig, err := base64.StdEncoding.DecodeString(tokenB64)
	if err != nil {
		return false
	}
	h := sha256.Sum256(Canonical(target, nonce))
	return ecdsa.VerifyASN1(pub, h[:], sig)
}
