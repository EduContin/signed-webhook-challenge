package telemetry

import "testing"

func TestDefaultMetricsCanIncrement(t *testing.T) {
	metrics := Default()

	metrics.AddAccepted()
	metrics.AddBalanceRequest()
	metrics.AddRejected("test_reason")
	metrics.AddUnexpectedError()
}
