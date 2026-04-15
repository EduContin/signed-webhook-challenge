package ledger

import (
	"sync"

	"github.com/shopspring/decimal"
)

// Ledger stores user balances in memory and protects all access with a mutex.
type Ledger struct {
	mu       sync.RWMutex
	balances map[string]map[string]decimal.Decimal
}

// New creates an empty in-memory ledger.
func New() *Ledger {
	return &Ledger{
		balances: make(map[string]map[string]decimal.Decimal),
	}
}

// Add applies an amount delta to a user's asset balance.
func (l *Ledger) Add(user string, asset string, amount decimal.Decimal) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.balances[user]; !ok {
		l.balances[user] = make(map[string]decimal.Decimal)
	}

	current := l.balances[user][asset]
	l.balances[user][asset] = current.Add(amount)
}

// Balance returns a copy of the user's balances formatted as decimal strings.
func (l *Ledger) Balance(user string) map[string]string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	userBalances, ok := l.balances[user]
	if !ok {
		return map[string]string{}
	}

	result := make(map[string]string, len(userBalances))
	for asset, amount := range userBalances {
		result[asset] = amount.String()
	}

	return result
}
