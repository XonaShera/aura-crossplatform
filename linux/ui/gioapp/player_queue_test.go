package gioapp

import "testing"

func TestQueueRowKeyMapsToRealIndex(t *testing.T) {
	for _, idx := range []int{0, 1, 7, 42} {
		if got := queueIndexByKey(queueRowKey(idx)); got != idx {
			t.Fatalf("queueIndexByKey(queueRowKey(%d)) = %d", idx, got)
		}
	}
}

func TestQueueIndexByKeyInvalid(t *testing.T) {
	for _, key := range []string{"", "queue:row:", "queue:row:x", "other:row:3", "queue:row:-2"} {
		if got := queueIndexByKey(key); got != -1 {
			t.Fatalf("queueIndexByKey(%q) = %d, want -1", key, got)
		}
	}
}
