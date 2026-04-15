package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"signed-webhook-challenge/internal/server"
	"signed-webhook-challenge/internal/signature"
)

const testSecret = "test-secret"

var testNow = time.Unix(1_700_000_000, 0)

func TestWebhookAcceptsAndAccumulatesBalances(t *testing.T) {
	handler := newTestHandler()

	postWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"0.1"}`,
	})
	postWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-2",
		Body:      `{"user":"alice","asset":"BTC","amount":"0.2"}`,
	})

	balances := getBalances(t, handler, "alice")
	if balances["BTC"] != "0.3" {
		t.Fatalf("expected BTC balance 0.3, got %q", balances["BTC"])
	}
}

func TestWebhookAcceptsNegativeAmounts(t *testing.T) {
	handler := newTestHandler()

	postWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"USD","amount":"5"}`,
	})
	postWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-2",
		Body:      `{"user":"alice","asset":"USD","amount":"-1.25"}`,
	})

	balances := getBalances(t, handler, "alice")
	if balances["USD"] != "3.75" {
		t.Fatalf("expected USD balance 3.75, got %q", balances["USD"])
	}
}

func TestWebhookRejectsInvalidSignature(t *testing.T) {
	handler := newTestHandler()
	response := sendWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
		Signature: "bad-signature",
	})

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
}

func TestWebhookRejectsMissingSignature(t *testing.T) {
	handler := newTestHandler()
	response := sendWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
		NoSign:    true,
	})

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
}

func TestWebhookRejectsStaleTimestamp(t *testing.T) {
	handler := newTestHandler()
	stale := testNow.Add(-6 * time.Minute)
	response := sendWebhook(t, handler, signedWebhook{
		Timestamp: timestampString(stale),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
	})

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.Code)
	}
}

func TestWebhookRejectsMalformedTimestamp(t *testing.T) {
	handler := newTestHandler()
	response := sendWebhook(t, handler, signedWebhook{
		Timestamp: "not-a-timestamp",
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
	})

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
	}
}

func TestWebhookRejectsReplayNonce(t *testing.T) {
	handler := newTestHandler()
	webhook := signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
	}

	postWebhook(t, handler, webhook)
	response := sendWebhook(t, handler, webhook)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d", http.StatusConflict, response.Code)
	}
}

func TestWebhookRejectsInvalidBodies(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid amount",
			body: `{"user":"alice","asset":"BTC","amount":"not-decimal"}`,
		},
		{
			name: "malformed json",
			body: `{"user":"alice","asset":"BTC","amount":"1"`,
		},
		{
			name: "missing user",
			body: `{"user":"","asset":"BTC","amount":"1"}`,
		},
		{
			name: "missing asset",
			body: `{"user":"alice","asset":"","amount":"1"}`,
		},
	}

	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newTestHandler()
			response := sendWebhook(t, handler, signedWebhook{
				Timestamp: timestampString(testNow),
				Nonce:     "nonce-" + strconv.Itoa(index),
				Body:      test.body,
			})

			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, response.Code)
			}
		})
	}
}

func TestWebhookRejectsOversizedBody(t *testing.T) {
	srv := server.New(server.Config{
		Secret:             []byte(testSecret),
		TimestampTolerance: 5 * time.Minute,
		MaxBodyBytes:       8,
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time {
			return testNow
		},
	})

	response := sendWebhook(t, srv.Routes(), signedWebhook{
		Timestamp: timestampString(testNow),
		Nonce:     "nonce-1",
		Body:      `{"user":"alice","asset":"BTC","amount":"1"}`,
	})

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got %d", http.StatusRequestEntityTooLarge, response.Code)
	}
}

func TestBalanceReturnsUnknownUserAndRejectsWrongMethod(t *testing.T) {
	handler := newTestHandler()

	balances := getBalances(t, handler, "unknown")
	if len(balances) != 0 {
		t.Fatalf("expected no balances, got %#v", balances)
	}

	request := httptest.NewRequest(http.MethodPost, "/balance/alice", http.NoBody)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, response.Code)
	}
}

func TestWebhookRejectsWrongMethod(t *testing.T) {
	handler := newTestHandler()
	request := httptest.NewRequest(http.MethodGet, "/webhook", http.NoBody)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, response.Code)
	}
}

func TestConcurrentWebhooksAreRaceFree(t *testing.T) {
	handler := newTestHandler()

	const requests = 50
	var wg sync.WaitGroup
	wg.Add(requests)

	for i := range requests {
		go func(i int) {
			defer wg.Done()
			postWebhook(t, handler, signedWebhook{
				Timestamp: timestampString(testNow),
				Nonce:     "nonce-" + strconv.Itoa(i),
				Body:      `{"user":"alice","asset":"BTC","amount":"0.1"}`,
			})
		}(i)
	}

	wg.Wait()

	balances := getBalances(t, handler, "alice")
	if balances["BTC"] != "5" {
		t.Fatalf("expected BTC balance 5, got %q", balances["BTC"])
	}
}

func newTestHandler() http.Handler {
	srv := server.New(server.Config{
		Secret:             []byte(testSecret),
		TimestampTolerance: 5 * time.Minute,
		MaxBodyBytes:       1 << 20,
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time {
			return testNow
		},
	})

	return srv.Routes()
}

type signedWebhook struct {
	Timestamp string
	Nonce     string
	Body      string
	Signature string
	NoSign    bool
}

func sendWebhook(t *testing.T, handler http.Handler, webhook signedWebhook) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewBufferString(webhook.Body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Timestamp", webhook.Timestamp)
	request.Header.Set("X-Nonce", webhook.Nonce)
	request.Header.Set("X-Request-ID", "test-request")

	if !webhook.NoSign {
		providedSignature := webhook.Signature
		if providedSignature == "" {
			providedSignature = signature.ComputeHex(
				[]byte(testSecret),
				webhook.Timestamp,
				webhook.Nonce,
				[]byte(webhook.Body),
			)
		}
		request.Header.Set("X-Signature", providedSignature)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	return response
}

func postWebhook(t *testing.T, handler http.Handler, webhook signedWebhook) {
	t.Helper()

	response := sendWebhook(t, handler, webhook)
	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %s", http.StatusOK, response.Code, response.Body.String())
	}
}

func getBalances(t *testing.T, handler http.Handler, user string) map[string]string {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, "/balance/"+user, http.NoBody)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %s", http.StatusOK, response.Code, response.Body.String())
	}

	var parsed struct {
		User     string            `json:"user"`
		Balances map[string]string `json:"balances"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode balance response: %v", err)
	}
	if parsed.User != user {
		t.Fatalf("expected response user %q, got %q", user, parsed.User)
	}

	return parsed.Balances
}

func timestampString(ts time.Time) string {
	return strconv.FormatInt(ts.Unix(), 10)
}
