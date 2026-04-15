package nonce

import (
	"sync"
	"time"
)

// Store keeps recently accepted nonces in memory and is safe for concurrent use.
type Store struct {
	mu     sync.Mutex
	ttl    time.Duration
	nonces map[string]time.Time
}

// NewStore creates a nonce store that keeps entries for ttl.
func NewStore(ttl time.Duration) *Store {
	return &Store{
		ttl:    ttl,
		nonces: make(map[string]time.Time),
	}
}

// CheckAndRecord atomically rejects reused nonces and records new ones.
func (s *Store) CheckAndRecord(nonce string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(now)

	if _, exists := s.nonces[nonce]; exists {
		return false
	}

	s.nonces[nonce] = now
	return true
}

func (s *Store) pruneLocked(now time.Time) {
	cutoff := now.Add(-s.ttl)
	for nonce, seenAt := range s.nonces {
		if !seenAt.After(cutoff) {
			delete(s.nonces, nonce)
		}
	}
}
