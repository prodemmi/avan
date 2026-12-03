package notifiers

import (
	"avan/internal/db/sqlc"
	"reflect"
	"testing"
	"time"
)

func target(id, weight, order int64) routeTarget {
	return routeTarget{provider: sqlc.Provider{ID: id}, weight: weight, fallbackOrder: order}
}

func TestOrderTargetsFollowsFallbackOrderAndWeight(t *testing.T) {
	members := []routeTarget{
		target(1, 1, 1),
		target(2, 3, 1),
		target(3, 5, 2),
	}

	ordered := orderTargets(members, func(int64) int64 { return 0 })
	ids := make([]int64, len(ordered))
	for index, item := range ordered {
		ids[index] = item.provider.ID
	}
	if !reflect.DeepEqual(ids, []int64{1, 2, 3}) {
		t.Fatalf("draw 0 order = %v, want [1 2 3]", ids)
	}

	ordered = orderTargets(members, func(int64) int64 { return 1 })
	ids = ids[:0]
	for _, item := range ordered {
		ids = append(ids, item.provider.ID)
	}
	if !reflect.DeepEqual(ids, []int64{2, 1, 3}) {
		t.Fatalf("draw 1 order = %v, want [2 1 3]", ids)
	}
}

func TestOrderTargetsNeverDropsMembers(t *testing.T) {
	members := []routeTarget{target(1, 1, 1), target(2, 1, 1), target(3, 1, 3)}
	ordered := orderTargets(members, func(total int64) int64 { return total - 1 })
	if len(ordered) != len(members) {
		t.Fatalf("ordered %d of %d members", len(ordered), len(members))
	}
	last := ordered[len(ordered)-1]
	if last.provider.ID != 3 {
		t.Fatalf("highest fallback order should be last, got %d", last.provider.ID)
	}
}

func TestRetryPolicyDelayBacksOff(t *testing.T) {
	policy := retryPolicy{retryDelay: 500 * time.Millisecond, backoff: 2}
	want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second}
	for attempt, expected := range want {
		if got := policy.delay(attempt); got != expected {
			t.Fatalf("delay(%d) = %v, want %v", attempt, got, expected)
		}
	}
}

func TestUnhealthyCircuitBreaker(t *testing.T) {
	if unhealthy(sqlc.ProviderHealthPostgresqlRow{Total: 4, Errors: 4}) {
		t.Fatal("fewer than five attempts must not open the circuit")
	}
	if !unhealthy(sqlc.ProviderHealthPostgresqlRow{Total: 10, Errors: 5}) {
		t.Fatal("half of ten attempts must open the circuit")
	}
	if unhealthy(sqlc.ProviderHealthPostgresqlRow{Total: 10, Errors: 4}) {
		t.Fatal("below half error rate must stay healthy")
	}
}
