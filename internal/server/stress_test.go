package server_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"signed-webhook-challenge/internal/signature"
)

func TestStressConcurrentAcceptedWebhooks(t *testing.T) {
	requireStress(t)

	handler := newTestHandler()

	const (
		totalRequests = 20_000
		workers       = 200
	)

	started := time.Now()
	runConcurrentRequests(t, workers, totalRequests, func(i int) error {
		body := `{"user":"stress","asset":"USD","amount":"0.01"}`
		response := sendSignedRequest(handler, timestampString(testNow), "stress-nonce-"+strconv.Itoa(i), body)
		if response.Code != http.StatusOK {
			return fmt.Errorf("request %d returned status %d: %s", i, response.Code, response.Body.String())
		}

		return nil
	})

	balances := getBalances(t, handler, "stress")
	if balances["USD"] != "200" {
		t.Fatalf("expected USD balance 200, got %q", balances["USD"])
	}

	t.Logf(
		"accepted %d signed webhooks with %d workers in %s",
		totalRequests,
		workers,
		time.Since(started).Round(time.Millisecond),
	)
}

func TestStressConcurrentNonceReplay(t *testing.T) {
	requireStress(t)

	handler := newTestHandler()

	const (
		totalRequests = 2_000
		workers       = 200
	)

	var accepted int
	var replayed int
	var mu sync.Mutex

	body := `{"user":"replay","asset":"USD","amount":"1"}`
	started := time.Now()
	runConcurrentRequests(t, workers, totalRequests, func(_ int) error {
		response := sendSignedRequest(handler, timestampString(testNow), "same-nonce", body)

		mu.Lock()
		defer mu.Unlock()

		switch response.Code {
		case http.StatusOK:
			accepted++
		case http.StatusConflict:
			replayed++
		default:
			return fmt.Errorf("unexpected status %d: %s", response.Code, response.Body.String())
		}

		return nil
	})

	if accepted != 1 {
		t.Fatalf("expected exactly 1 accepted replay request, got %d", accepted)
	}
	if replayed != totalRequests-1 {
		t.Fatalf("expected %d replay rejections, got %d", totalRequests-1, replayed)
	}

	balances := getBalances(t, handler, "replay")
	if balances["USD"] != "1" {
		t.Fatalf("expected replay user USD balance 1, got %q", balances["USD"])
	}

	t.Logf(
		"processed %d duplicate nonce requests with %d workers in %s",
		totalRequests,
		workers,
		time.Since(started).Round(time.Millisecond),
	)
}

func requireStress(t *testing.T) {
	t.Helper()

	if os.Getenv("RUN_STRESS") != "1" {
		t.Skip("set RUN_STRESS=1 to run opt-in stress tests")
	}
}

func runConcurrentRequests(t *testing.T, workers int, totalRequests int, send func(int) error) {
	t.Helper()

	jobs := make(chan int)

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()

			for i := range jobs {
				if err := send(i); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				}
			}
		}()
	}

	for i := range totalRequests {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	if firstErr != nil {
		t.Fatal(firstErr)
	}
}

func sendSignedRequest(handler http.Handler, timestamp string, nonce string, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Timestamp", timestamp)
	request.Header.Set("X-Nonce", nonce)
	request.Header.Set("X-Signature", signature.ComputeHex([]byte(testSecret), timestamp, nonce, []byte(body)))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	return response
}
