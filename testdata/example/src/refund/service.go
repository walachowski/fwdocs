// @node refund-service
package refund

// @requirement refund-window
func allowed(daysSinceDelivery int) bool { return daysSinceDelivery <= 30 }

// @requirement refund-to-original-method
// @concept idempotency
func execute(orderID string) error { return nil }
