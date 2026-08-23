package playclock

import (
	"testing"
	"time"
)

func TestNewAppliesDefaults(t *testing.T) {
	t.Parallel()

	tl := New()

	if tl.tailBuffer != DefaultTailBuffer {
		t.Fatalf("expected the default tail buffer %v, got %v", DefaultTailBuffer, tl.tailBuffer)
	}

	if tl.now == nil {
		t.Fatal("expected a clock to be installed")
	}
}

func TestWithTailBuffer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    time.Duration
		expected time.Duration
	}{
		{name: "positive is honored", input: ms(250), expected: ms(250)},
		{name: "zero disables the window", input: 0, expected: 0},
		{name: "negative clamps to zero", input: -time.Second, expected: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tl := New(WithTailBuffer(tt.input))
			if tl.tailBuffer != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, tl.tailBuffer)
			}
		})
	}
}

func TestWithNowFunc(t *testing.T) {
	t.Parallel()

	tl := New(WithNowFunc(func() time.Time { return at(42) }))
	if got := tl.now(); !got.Equal(at(42)) {
		t.Fatalf("expected the injected clock to be used, got %v", got)
	}

	tl = New(WithNowFunc(nil))
	if tl.now == nil {
		t.Fatal("expected the default clock to be retained when nil is supplied")
	}
}
