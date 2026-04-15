package nonce

import (
	"sync"
	"testing"
	"time"
)

func TestStoreRejectsReplayWithinTTL(t *testing.T) {
	store := NewStore(5 * time.Minute)
	now := time.Unix(1_700_000_000, 0)

	if !store.CheckAndRecord("nonce-1", now) {
		t.Fatal("expected first nonce use to be accepted")
	}
	if store.CheckAndRecord("nonce-1", now.Add(time.Minute)) {
		t.Fatal("expected replayed nonce to be rejected")
	}
}

func TestStorePrunesExpiredNonces(t *testing.T) {
	store := NewStore(5 * time.Minute)
	now := time.Unix(1_700_000_000, 0)

	if !store.CheckAndRecord("nonce-1", now) {
		t.Fatal("expected first nonce use to be accepted")
	}
	if !store.CheckAndRecord("nonce-1", now.Add(6*time.Minute)) {
		t.Fatal("expected nonce to be accepted again after TTL pruning")
	}
}

func TestStoreConcurrentSameNonceAllowsOneWinner(t *testing.T) {
	store := NewStore(5 * time.Minute)
	now := time.Unix(1_700_000_000, 0)

	const requests = 100
	var accepted int
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(requests)

	for range requests {
		go func() {
			defer wg.Done()
			if store.CheckAndRecord("same-nonce", now) {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if accepted != 1 {
		t.Fatalf("expected exactly one accepted nonce, got %d", accepted)
	}
}
