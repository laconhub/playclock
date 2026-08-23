package playclock

import "testing"

func TestChunk_IsValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		chunk    Chunk
		expected bool
	}{
		{name: "positive duration", chunk: Chunk{Duration: ms(1)}, expected: true},
		{name: "zero duration", chunk: Chunk{Duration: 0}, expected: false},
		{name: "negative duration", chunk: Chunk{Duration: -ms(1)}, expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.chunk.IsValid(); got != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}

func TestGap_EndedAt(t *testing.T) {
	t.Parallel()

	gap := Gap{StartedAt: at(100), Duration: ms(50)}

	if got := gap.EndedAt(); !got.Equal(at(150)) {
		t.Fatalf("expected the gap to end at 150ms, got %v", got.Sub(base))
	}
}

func TestGap_EndedAtZeroValue(t *testing.T) {
	t.Parallel()

	var gap Gap

	if got := gap.EndedAt(); !got.IsZero() {
		t.Fatalf("expected a zero time, got %v", got)
	}
}
