package playclock_test

import (
	"fmt"
	"time"

	"github.com/laconhub/playclock"
)

// A timeline is built by recording each chunk as it is handed to the client.
func ExampleNew() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New(playclock.WithTailBuffer(0))
	tl.Append(start, 100*time.Millisecond)
	tl.Append(start.Add(10*time.Millisecond), 100*time.Millisecond)

	fmt.Println(tl.EndsAt().Sub(start))
	// Output: 200ms
}

// A chunk generated more slowly than the previous one plays leaves the client
// silent, and everything after it shifts by that silence. Summing durations
// misses this; the reconstructed timeline does not.
func ExampleTimeline_EndsAt() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New(playclock.WithTailBuffer(0))
	tl.Append(start, 100*time.Millisecond)                           // plays 0..100ms
	tl.Append(start.Add(300*time.Millisecond), 100*time.Millisecond) // arrives late

	naive := 200 * time.Millisecond
	actual := tl.EndsAt().Sub(start)

	fmt.Printf("naive %v, reconstructed %v\n", naive, actual)
	// Output: naive 200ms, reconstructed 400ms
}

// The position is what a caller needs to resume an interrupted utterance from
// where it stopped.
func ExampleTimeline_StateAt() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New(playclock.WithTailBuffer(0))
	tl.Append(start, 100*time.Millisecond)
	tl.Append(start.Add(10*time.Millisecond), 100*time.Millisecond)

	state := tl.StateAt(start.Add(150 * time.Millisecond))

	fmt.Println(state.IsPlaying, state.Chunk.Index, state.Offset, state.Remaining)
	// Output: true 1 50ms 50ms
}

// Inside the tail buffer the stream has most likely finished, so playback is
// reported as ongoing without a position. Callers that resume from a position
// must check for one rather than branch on IsPlaying alone.
func ExampleState_HasPosition() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New(playclock.WithTailBuffer(200 * time.Millisecond))
	tl.Append(start, 100*time.Millisecond)

	state := tl.StateAt(start.Add(150 * time.Millisecond))

	fmt.Println(state.IsPlaying, state.HasPosition())
	// Output: true false
}

// Gaps measure whether the generator kept up with realtime.
func ExampleTimeline_Gaps() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New()
	tl.Append(start, 100*time.Millisecond)
	tl.Append(start.Add(250*time.Millisecond), 100*time.Millisecond)

	for _, gap := range tl.Gaps() {
		fmt.Printf("stalled %v after chunk %d\n", gap.Duration, gap.AfterIndex)
	}
	// Output: stalled 150ms after chunk 0
}

// Stats compares audible time against stall time, which says how much of a
// stream was stutter.
func ExampleTimeline_Stats() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New()
	tl.Append(start, 100*time.Millisecond)
	tl.Append(start.Add(200*time.Millisecond), 100*time.Millisecond)

	stats := tl.Stats()

	fmt.Printf("audio %v, stalled %v across %d gaps, elapsed %v\n",
		stats.Audio, stats.GapTime, stats.Gaps, stats.Elapsed())
	// Output: audio 200ms, stalled 100ms across 1 gaps, elapsed 300ms
}
