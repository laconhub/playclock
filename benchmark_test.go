package playclock

import (
	"testing"
	"time"
)

// buildTimeline produces a timeline of n chunks, stalling every fourth one so
// the benchmark exercises the cursor adjustment rather than a clean stream.
func buildTimeline(n int) *Timeline {
	tl := New(WithTailBuffer(0))

	cursor := base

	for i := range n {
		if i%4 == 3 {
			cursor = cursor.Add(50 * time.Millisecond)
		}

		tl.Append(cursor, 20*time.Millisecond)
		cursor = cursor.Add(20 * time.Millisecond)
	}

	return tl
}

func BenchmarkTimeline_Append(b *testing.B) {
	tl := New()
	sentAt := base

	b.ReportAllocs()

	for b.Loop() {
		tl.Append(sentAt, 20*time.Millisecond)
		sentAt = sentAt.Add(20 * time.Millisecond)
	}
}

func BenchmarkTimeline_StateAt(b *testing.B) {
	for _, size := range []int{10, 100, 1000} {
		b.Run(sizeName(size), func(b *testing.B) {
			tl := buildTimeline(size)
			instant := tl.EndsAt().Add(-time.Millisecond)

			b.ReportAllocs()

			for b.Loop() {
				_ = tl.StateAt(instant)
			}
		})
	}
}

func BenchmarkTimeline_EndsAt(b *testing.B) {
	tl := buildTimeline(100)

	b.ReportAllocs()

	for b.Loop() {
		_ = tl.EndsAt()
	}
}

func BenchmarkTimeline_Gaps(b *testing.B) {
	tl := buildTimeline(100)

	b.ReportAllocs()

	for b.Loop() {
		_ = tl.Gaps()
	}
}

func BenchmarkTimeline_StateAtParallel(b *testing.B) {
	tl := buildTimeline(100)
	instant := tl.EndsAt().Add(-time.Millisecond)

	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = tl.StateAt(instant)
		}
	})
}

// sizeName renders a chunk count as a stable sub-benchmark name.
func sizeName(n int) string {
	switch n {
	case 10:
		return "chunks-10"
	case 100:
		return "chunks-100"
	default:
		return "chunks-1000"
	}
}
