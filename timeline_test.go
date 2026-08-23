package playclock

import (
	"sync"
	"testing"
	"time"
)

// base is a fixed anchor so tests read as arithmetic rather than wall-clock.
var base = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// at returns an instant offset from base.
func at(ms int) time.Time {
	return base.Add(time.Duration(ms) * time.Millisecond)
}

// ms is shorthand for a duration in milliseconds.
func ms(n int) time.Duration {
	return time.Duration(n) * time.Millisecond
}

// newTimeline builds a timeline with the tail buffer disabled, so tests that
// are not about the tail buffer are not silently extended by it.
func newTimeline(t *testing.T, opts ...Option) *Timeline {
	t.Helper()

	base := []Option{WithTailBuffer(0), WithNowFunc(func() time.Time { return at(0) })}

	return New(append(base, opts...)...)
}

func TestTimeline_AppendAssignsSequentialIndexes(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))
	tl.Append(at(100), ms(100))
	tl.Append(at(200), ms(100))

	if got := tl.Len(); got != 3 {
		t.Fatalf("expected 3 chunks, got %d", got)
	}

	state := tl.StateAt(at(150))
	if !state.HasPosition() || state.Chunk.Index != 1 {
		t.Fatalf("expected chunk 1, got %+v", state.Chunk)
	}
}

func TestTimeline_AppendDefaultsSendTimeToNow(t *testing.T) {
	t.Parallel()

	tl := New(WithTailBuffer(0), WithNowFunc(func() time.Time { return at(500) }))
	tl.Append(time.Time{}, ms(100))

	if got := tl.EndsAt(); !got.Equal(at(600)) {
		t.Fatalf("expected the send time to default to now, ends at %v", got)
	}
}

// TestTimeline_StateAtWithoutStalls covers the simple case where the generator
// keeps ahead of playback, so the timeline is just the sum of the durations.
func TestTimeline_StateAtWithoutStalls(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))
	tl.Append(at(10), ms(100))
	tl.Append(at(20), ms(100))

	tests := []struct {
		name          string
		instant       time.Time
		expectPlaying bool
		expectIndex   int
		expectOffset  time.Duration
	}{
		{name: "start of first chunk", instant: at(0), expectPlaying: true, expectIndex: 0},
		{name: "inside first chunk", instant: at(50), expectPlaying: true, expectIndex: 0, expectOffset: ms(50)},
		{name: "boundary belongs to next chunk", instant: at(100), expectPlaying: true, expectIndex: 1},
		{name: "inside last chunk", instant: at(250), expectPlaying: true, expectIndex: 2, expectOffset: ms(50)},
		{name: "exactly at the end", instant: at(300), expectPlaying: false, expectIndex: -1},
		{name: "past the end", instant: at(400), expectPlaying: false, expectIndex: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tl.StateAt(tt.instant)
			if state.IsPlaying != tt.expectPlaying {
				t.Fatalf("expected IsPlaying=%v, got %v", tt.expectPlaying, state.IsPlaying)
			}

			if tt.expectIndex < 0 {
				if state.HasPosition() {
					t.Fatalf("expected no position, got chunk %d", state.Chunk.Index)
				}

				return
			}

			if !state.HasPosition() {
				t.Fatal("expected a position")
			}

			if state.Chunk.Index != tt.expectIndex {
				t.Fatalf("expected chunk %d, got %d", tt.expectIndex, state.Chunk.Index)
			}

			if state.Offset != tt.expectOffset {
				t.Fatalf("expected offset %v, got %v", tt.expectOffset, state.Offset)
			}
		})
	}
}

// TestTimeline_StallPushesTimelineLater is the reason this package exists: a
// chunk generated more slowly than the previous one plays leaves the client
// silent, and everything after it shifts by that silence.
func TestTimeline_StallPushesTimelineLater(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))   // plays 0..100
	tl.Append(at(300), ms(100)) // arrives late; plays 300..400

	// The naive estimate would put the end at 200: two chunks of 100ms from 0.
	if naive := at(200); tl.EndsAt().Equal(naive) {
		t.Fatal("timeline ignored the stall and used the naive sum of durations")
	}

	if got := tl.EndsAt(); !got.Equal(at(400)) {
		t.Fatalf("expected playback to end at 400ms, got %v", got.Sub(base))
	}

	// At 250ms the naive estimate says playback finished 50ms ago; in reality
	// the client is waiting for the second chunk and the stream is not over.
	state := tl.StateAt(at(250))
	if !state.IsPlaying {
		t.Fatal("expected the stream to still be in flight during the stall")
	}

	if state.HasPosition() {
		t.Fatalf("expected no position during a stall, got chunk %d", state.Chunk.Index)
	}

	// And playback really is ongoing afterwards.
	state = tl.StateAt(at(350))
	if !state.HasPosition() || state.Chunk.Index != 1 {
		t.Fatalf("expected chunk 1 at 350ms, got %+v", state)
	}

	if state.Offset != ms(50) {
		t.Fatalf("expected offset 50ms, got %v", state.Offset)
	}
}

// TestTimeline_StallErrorAccumulates guards the property that makes the naive
// estimate progressively worse: every stall shifts everything after it.
func TestTimeline_StallErrorAccumulates(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))   // 0..100
	tl.Append(at(200), ms(100)) // stalled 100ms; plays 200..300
	tl.Append(at(400), ms(100)) // stalled 100ms; plays 400..500

	// Naive: 300ms of audio from 0 => ends at 300. Real end is 500.
	if got := tl.EndsAt(); !got.Equal(at(500)) {
		t.Fatalf("expected end at 500ms, got %v", got.Sub(base))
	}

	stats := tl.Stats()
	if stats.Audio != ms(300) {
		t.Fatalf("expected 300ms of audio, got %v", stats.Audio)
	}

	if stats.GapTime != ms(200) {
		t.Fatalf("expected 200ms of stall, got %v", stats.GapTime)
	}

	if stats.Elapsed() != ms(500) {
		t.Fatalf("expected 500ms elapsed, got %v", stats.Elapsed())
	}
}

func TestTimeline_TailBuffer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		tailBuffer    time.Duration
		instant       time.Time
		expectPlaying bool
	}{
		{name: "disabled ends with the timeline", tailBuffer: 0, instant: at(100), expectPlaying: false},
		{name: "last instant before the timeline ends", tailBuffer: 0, instant: at(99), expectPlaying: true},
		{name: "inside the window", tailBuffer: ms(50), instant: at(120), expectPlaying: true},
		{name: "last instant inside the window", tailBuffer: ms(50), instant: at(149), expectPlaying: true},
		{name: "at the far edge", tailBuffer: ms(50), instant: at(150), expectPlaying: false},
		{name: "past the window", tailBuffer: ms(50), instant: at(151), expectPlaying: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tl := New(WithTailBuffer(tt.tailBuffer))
			tl.Append(at(0), ms(100))

			state := tl.StateAt(tt.instant)
			if state.IsPlaying != tt.expectPlaying {
				t.Fatalf("expected IsPlaying=%v, got %v", tt.expectPlaying, state.IsPlaying)
			}
		})
	}
}

// TestTimeline_TailBufferGivesNoPosition is the subtle contract: inside the tail
// buffer the stream has most likely finished, so reporting a position would
// invite callers to resume an utterance that already completed.
func TestTimeline_TailBufferGivesNoPosition(t *testing.T) {
	t.Parallel()

	tl := New(WithTailBuffer(ms(100)))
	tl.Append(at(0), ms(100))

	state := tl.StateAt(at(150))
	if !state.IsPlaying {
		t.Fatal("expected the tail buffer to keep playback ongoing")
	}

	if state.HasPosition() {
		t.Fatalf("expected no position inside the tail buffer, got chunk %d", state.Chunk.Index)
	}
}

func TestTimeline_Remaining(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))
	tl.Append(at(300), ms(100)) // stalls 200ms, so the end is 400ms not 200ms

	tests := []struct {
		name     string
		instant  time.Time
		expected time.Duration
	}{
		{name: "counts the stall still to come", instant: at(50), expected: ms(350)},
		{name: "during the stall", instant: at(200), expected: ms(200)},
		{name: "in the final chunk", instant: at(350), expected: ms(50)},
		{name: "after the end", instant: at(500), expected: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tl.StateAt(tt.instant).Remaining; got != tt.expected {
				t.Fatalf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}

func TestTimeline_StateAtBeforeStreamStart(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(100), ms(100))

	state := tl.StateAt(at(50))
	if state.IsPlaying {
		t.Fatal("expected nothing to be playing before the stream started")
	}
}

func TestTimeline_EmptyTimeline(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)

	if state := tl.StateAt(at(0)); state.IsPlaying || state.HasPosition() {
		t.Fatalf("expected an empty state, got %+v", state)
	}

	if got := tl.EndsAt(); !got.IsZero() {
		t.Fatalf("expected a zero end time, got %v", got)
	}

	if got := len(tl.Gaps()); got != 0 {
		t.Fatalf("expected no gaps, got %d", got)
	}

	if got := tl.Stats(); got.Chunks != 0 || got.Elapsed() != 0 {
		t.Fatalf("expected empty stats, got %+v", got)
	}
}

// TestTimeline_ChunksWithoutDurationAreIgnored covers control frames and empty
// payloads, which occupy no audible time.
func TestTimeline_ChunksWithoutDurationAreIgnored(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), 0)
	tl.Append(at(0), -ms(50))

	if state := tl.StateAt(at(0)); state.IsPlaying {
		t.Fatal("expected chunks without audible time not to start playback")
	}

	tl.Append(at(0), ms(100))

	if state := tl.StateAt(at(50)); !state.HasPosition() {
		t.Fatal("expected the playable chunk to be located")
	}
}

func TestTimeline_InsertOutOfOrder(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Insert(Chunk{Index: 2, SentAt: at(20), Duration: ms(100)})
	tl.Insert(Chunk{Index: 0, SentAt: at(0), Duration: ms(100)})
	tl.Insert(Chunk{Index: 1, SentAt: at(10), Duration: ms(100)})

	tests := []struct {
		name        string
		instant     time.Time
		expectIndex int
	}{
		{name: "first chunk", instant: at(50), expectIndex: 0},
		{name: "second chunk", instant: at(150), expectIndex: 1},
		{name: "third chunk", instant: at(250), expectIndex: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tl.StateAt(tt.instant)
			if !state.HasPosition() || state.Chunk.Index != tt.expectIndex {
				t.Fatalf("expected chunk %d, got %+v", tt.expectIndex, state.Chunk)
			}
		})
	}
}

func TestTimeline_InsertReplacesSameIndex(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Insert(Chunk{Index: 0, SentAt: at(0), Duration: ms(100)})
	tl.Insert(Chunk{Index: 0, SentAt: at(0), Duration: ms(200)})

	if got := tl.Len(); got != 1 {
		t.Fatalf("expected the chunk to be replaced, got %d chunks", got)
	}

	if got := tl.EndsAt(); !got.Equal(at(200)) {
		t.Fatalf("expected the replacement duration to apply, ends at %v", got.Sub(base))
	}
}

// TestTimeline_InsertOutOfOrderAnchorsAtEarliestSend guards the anchor: a chunk
// recorded first but belonging later must not become the start of the stream.
func TestTimeline_InsertOutOfOrderAnchorsAtEarliestSend(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Insert(Chunk{Index: 1, SentAt: at(100), Duration: ms(100)})
	tl.Insert(Chunk{Index: 0, SentAt: at(0), Duration: ms(100)})

	if got := tl.Stats().StartedAt; !got.Equal(at(0)) {
		t.Fatalf("expected the stream to start at 0ms, got %v", got.Sub(base))
	}
}

func TestTimeline_Gaps(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))   // 0..100
	tl.Append(at(250), ms(100)) // stalled 150ms
	tl.Append(at(300), ms(100)) // arrives during playback: no stall
	tl.Append(at(600), ms(100)) // stalled 150ms

	gaps := tl.Gaps()
	if len(gaps) != 2 {
		t.Fatalf("expected 2 gaps, got %d: %+v", len(gaps), gaps)
	}

	expected := []Gap{
		{AfterIndex: 0, StartedAt: at(100), Duration: ms(150)},
		{AfterIndex: 2, StartedAt: at(450), Duration: ms(150)},
	}

	for i, want := range expected {
		if gaps[i].AfterIndex != want.AfterIndex {
			t.Fatalf("gap %d: expected AfterIndex %d, got %d", i, want.AfterIndex, gaps[i].AfterIndex)
		}

		if !gaps[i].StartedAt.Equal(want.StartedAt) {
			t.Fatalf("gap %d: expected start %v, got %v", i, want.StartedAt.Sub(base), gaps[i].StartedAt.Sub(base))
		}

		if gaps[i].Duration != want.Duration {
			t.Fatalf("gap %d: expected duration %v, got %v", i, want.Duration, gaps[i].Duration)
		}

		if !gaps[i].EndedAt().Equal(want.StartedAt.Add(want.Duration)) {
			t.Fatalf("gap %d: EndedAt disagrees with StartedAt plus Duration", i)
		}
	}
}

// TestTimeline_NoGapBeforeFirstChunk guards against reporting the interval
// before playback began as a stall.
func TestTimeline_NoGapBeforeFirstChunk(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(1000), ms(100))

	if got := tl.Gaps(); len(got) != 0 {
		t.Fatalf("expected no gaps, got %+v", got)
	}
}

func TestTimeline_Reset(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))
	tl.Append(at(100), ms(100))
	tl.Reset()

	if got := tl.Len(); got != 0 {
		t.Fatalf("expected the timeline to be empty, got %d chunks", got)
	}

	// A new stream must be anchored at its own first chunk, not at the old one.
	tl.Append(at(1000), ms(100))

	if got := tl.Stats().StartedAt; !got.Equal(at(1000)) {
		t.Fatalf("expected the new stream to start at 1000ms, got %v", got.Sub(base))
	}

	if got := tl.EndsAt(); !got.Equal(at(1100)) {
		t.Fatalf("expected the new stream to end at 1100ms, got %v", got.Sub(base))
	}

	state := tl.StateAt(at(1050))
	if !state.HasPosition() || state.Chunk.Index != 0 {
		t.Fatalf("expected index numbering to restart, got %+v", state.Chunk)
	}
}

func TestTimeline_State(t *testing.T) {
	t.Parallel()

	tl := New(WithTailBuffer(0), WithNowFunc(func() time.Time { return at(50) }))
	tl.Append(at(0), ms(100))

	state := tl.State()
	if !state.HasPosition() || state.Offset != ms(50) {
		t.Fatalf("expected State to use the injected clock, got %+v", state)
	}
}

// TestTimeline_GapsReturnsIndependentSlice guards the documented promise that
// callers may retain and modify the result.
func TestTimeline_GapsReturnsIndependentSlice(t *testing.T) {
	t.Parallel()

	tl := newTimeline(t)
	tl.Append(at(0), ms(100))
	tl.Append(at(300), ms(100))

	gaps := tl.Gaps()
	gaps[0].Duration = time.Hour

	if got := tl.Gaps()[0].Duration; got != ms(200) {
		t.Fatalf("mutating the result changed the timeline, got %v", got)
	}
}

func TestTimeline_ConcurrentUse(t *testing.T) {
	t.Parallel()

	tl := New()

	var wg sync.WaitGroup

	for i := range 64 {
		wg.Go(func() {
			tl.Append(at(i*10), ms(10))
		})

		wg.Go(func() {
			// Dereference the returned chunk after the timeline's lock is gone:
			// handing out a pointer into the backing array would race here.
			if state := tl.State(); state.HasPosition() {
				_ = state.Chunk.Index
				_ = state.Chunk.Duration
			}

			_ = tl.Gaps()
			_ = tl.Stats()
			_ = tl.EndsAt()
		})
	}

	wg.Wait()

	if got := tl.Len(); got != 64 {
		t.Fatalf("expected 64 chunks, got %d", got)
	}
}
