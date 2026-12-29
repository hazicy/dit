package app

import "context"

// Run one scheduler pass deterministically rather than waiting on its ticker.
func RefreshDueSubscriptionsForTest(s *SubscriptionService, ctx context.Context) {
	s.refreshDueSubscriptions(ctx, make(map[string]int64))
}
