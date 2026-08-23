package playclock

import (
	"testing"
	"time"
)

func TestState_HasPosition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		state    State
		expected bool
	}{
		{name: "no chunk", state: State{}, expected: false},
		{name: "playing without a position", state: State{IsPlaying: true}, expected: false},
		{name: "playing with a position", state: State{IsPlaying: true, Chunk: &Chunk{}}, expected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.state.HasPosition(); got != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}

func TestStats_Elapsed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		stats    Stats
		expected time.Duration
	}{
		{
			name:     "empty timeline",
			stats:    Stats{},
			expected: 0,
		},
		{
			name:     "audio only",
			stats:    Stats{StartedAt: at(0), EndsAt: at(300), Audio: ms(300)},
			expected: ms(300),
		},
		{
			name:     "elapsed exceeds audio when the stream stalled",
			stats:    Stats{StartedAt: at(0), EndsAt: at(500), Audio: ms(300), GapTime: ms(200)},
			expected: ms(500),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.stats.Elapsed(); got != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}
