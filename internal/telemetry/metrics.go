package telemetry

import (
	"expvar"
	"sync"
)

var (
	defaultMetrics *Metrics
	defaultOnce    sync.Once
)

// Metrics wraps expvar counters used by the webhook service.
type Metrics struct {
	accepted         *expvar.Int
	balanceRequests  *expvar.Int
	unexpectedErrors *expvar.Int
	rejected         *expvar.Map
}

// Default returns the process-wide metrics registry.
func Default() *Metrics {
	defaultOnce.Do(func() {
		defaultMetrics = &Metrics{
			accepted:         expvar.NewInt("webhook_accepted_total"),
			balanceRequests:  expvar.NewInt("balance_requests_total"),
			unexpectedErrors: expvar.NewInt("webhook_unexpected_errors_total"),
			rejected:         expvar.NewMap("webhook_rejected_total"),
		}
	})

	return defaultMetrics
}

// AddAccepted increments the accepted webhook counter.
func (m *Metrics) AddAccepted() {
	m.accepted.Add(1)
}

// AddBalanceRequest increments the balance request counter.
func (m *Metrics) AddBalanceRequest() {
	m.balanceRequests.Add(1)
}

// AddUnexpectedError increments the unexpected error counter.
func (m *Metrics) AddUnexpectedError() {
	m.unexpectedErrors.Add(1)
}

// AddRejected increments the rejected request counter for a reason.
func (m *Metrics) AddRejected(reason string) {
	m.rejected.Add(reason, 1)
}
