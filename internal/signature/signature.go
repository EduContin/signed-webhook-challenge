package signature

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// ComputeHex returns the hex-encoded HMAC-SHA256 signature for a webhook body.
func ComputeHex(secret []byte, timestamp string, nonce string, body []byte) string {
	return hex.EncodeToString(compute(secret, timestamp, nonce, body))
}

// VerifyHex validates a hex-encoded HMAC-SHA256 signature in constant time.
func VerifyHex(secret []byte, timestamp string, nonce string, body []byte, providedSignature string) bool {
	decoded, err := hex.DecodeString(strings.TrimSpace(providedSignature))
	if err != nil {
		return false
	}

	expected := compute(secret, timestamp, nonce, body)
	if len(decoded) != len(expected) {
		return false
	}

	return hmac.Equal(decoded, expected)
}

func compute(secret []byte, timestamp string, nonce string, body []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	writeHMAC(mac, []byte(timestamp))
	writeHMAC(mac, []byte("\n"))
	writeHMAC(mac, []byte(nonce))
	writeHMAC(mac, []byte("\n"))
	writeHMAC(mac, body)

	return mac.Sum(nil)
}

func writeHMAC(mac hashWriter, data []byte) {
	_, _ = mac.Write(data)
}

type hashWriter interface {
	Write([]byte) (int, error)
}
