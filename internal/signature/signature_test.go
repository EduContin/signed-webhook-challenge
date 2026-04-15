package signature

import (
	"strings"
	"testing"
)

func TestComputeAndVerifyHex(t *testing.T) {
	secret := []byte("secret")
	timestamp := "1700000000"
	nonce := "nonce-1"
	body := []byte(`{"user":"alice","asset":"BTC","amount":"1.23"}`)

	signature := ComputeHex(secret, timestamp, nonce, body)

	if !VerifyHex(secret, timestamp, nonce, body, signature) {
		t.Fatal("expected computed signature to verify")
	}
	if !VerifyHex(secret, timestamp, nonce, body, strings.ToUpper(signature)) {
		t.Fatal("expected uppercase hex signature to verify")
	}
}

func TestVerifyHexRejectsTampering(t *testing.T) {
	secret := []byte("secret")
	timestamp := "1700000000"
	nonce := "nonce-1"
	body := []byte(`{"user":"alice","asset":"BTC","amount":"1.23"}`)
	signature := ComputeHex(secret, timestamp, nonce, body)

	tests := []struct {
		name      string
		timestamp string
		nonce     string
		body      []byte
		signature string
	}{
		{
			name:      "timestamp",
			timestamp: "1700000001",
			nonce:     nonce,
			body:      body,
			signature: signature,
		},
		{
			name:      "nonce",
			timestamp: timestamp,
			nonce:     "nonce-2",
			body:      body,
			signature: signature,
		},
		{
			name:      "body",
			timestamp: timestamp,
			nonce:     nonce,
			body:      []byte(`{"user":"alice","asset":"BTC","amount":"9.99"}`),
			signature: signature,
		},
		{
			name:      "malformed hex",
			timestamp: timestamp,
			nonce:     nonce,
			body:      body,
			signature: "not-hex",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if VerifyHex(secret, test.timestamp, test.nonce, test.body, test.signature) {
				t.Fatal("expected signature verification to fail")
			}
		})
	}
}
