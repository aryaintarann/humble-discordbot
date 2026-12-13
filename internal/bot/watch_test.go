package bot

import "testing"

func TestWatcher(t *testing.T) {
	var w watcher
	for n, step := range []struct{ online, want bool }{
		{true, false},  // baseline
		{false, false}, // one blip
		{true, false},
		{false, false},
		{false, true}, // down
		{false, false},
		{true, true}, // up
	} {
		if got := w.observe(step.online); got != step.want {
			t.Fatalf("step %d: got %v", n, got)
		}
	}
}
