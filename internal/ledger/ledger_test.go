package ledger

import (
	"strconv"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
)

func TestLedgerAddsExactDecimalBalances(t *testing.T) {
	ledger := New()

	ledger.Add("alice", "USD", decimal.RequireFromString("0.1"))
	ledger.Add("alice", "USD", decimal.RequireFromString("0.2"))
	ledger.Add("alice", "USD", decimal.RequireFromString("-0.05"))

	balances := ledger.Balance("alice")
	if balances["USD"] != "0.25" {
		t.Fatalf("expected USD balance 0.25, got %q", balances["USD"])
	}
}

func TestLedgerReturnsIndependentBalanceCopies(t *testing.T) {
	ledger := New()
	ledger.Add("alice", "BTC", decimal.RequireFromString("1"))

	balances := ledger.Balance("alice")
	balances["BTC"] = "999"

	freshBalances := ledger.Balance("alice")
	if freshBalances["BTC"] != "1" {
		t.Fatalf("expected stored balance to remain 1, got %q", freshBalances["BTC"])
	}
}

func TestLedgerConcurrentAdds(t *testing.T) {
	ledger := New()

	const requests = 1_000
	var wg sync.WaitGroup
	wg.Add(requests)

	for i := range requests {
		go func(i int) {
			defer wg.Done()
			ledger.Add("alice", "USD", decimal.RequireFromString("0.01"))
			ledger.Add("user-"+strconv.Itoa(i), "USD", decimal.RequireFromString("1"))
		}(i)
	}

	wg.Wait()

	balances := ledger.Balance("alice")
	if balances["USD"] != "10" {
		t.Fatalf("expected USD balance 10, got %q", balances["USD"])
	}
}
