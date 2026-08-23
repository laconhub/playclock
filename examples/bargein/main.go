// Command bargein shows what a server gets wrong when it estimates playback by
// summing chunk durations, and what it gets right by reconstructing the
// timeline.
//
//	go run ./examples/bargein
package main

import (
	"fmt"
	"time"

	"github.com/laconhub/playclock"
)

// chunk is one unit of synthesized audio: how long it plays, and how long the
// generator took to produce it.
type chunk struct {
	plays    time.Duration
	produced time.Duration
}

// stream is a sentence whose synthesis falls behind playback twice. Chunks 1
// and 3 each take longer to produce than the audio already queued ahead of
// them lasts, so the client runs dry waiting for each.
var stream = []chunk{
	{plays: 200 * time.Millisecond, produced: 60 * time.Millisecond},
	{plays: 200 * time.Millisecond, produced: 340 * time.Millisecond},
	{plays: 200 * time.Millisecond, produced: 80 * time.Millisecond},
	{plays: 200 * time.Millisecond, produced: 400 * time.Millisecond},
}

func main() {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tl := playclock.New(playclock.WithTailBuffer(0))

	// Replay the stream, recording each chunk at the moment it was handed off.
	sentAt := start
	audio := time.Duration(0)

	for _, c := range stream {
		sentAt = sentAt.Add(c.produced)

		tl.Append(sentAt, c.plays)

		audio += c.plays
	}

	naiveEnd := start.Add(audio)
	realEnd := tl.EndsAt()

	fmt.Println("== when does playback end? ==")
	fmt.Printf("  naive (start + total duration): %v\n", naiveEnd.Sub(start))
	fmt.Printf("  reconstructed:                  %v\n", realEnd.Sub(start))
	fmt.Printf("  the naive estimate is %v early\n", realEnd.Sub(naiveEnd))

	fmt.Println()
	fmt.Println("== a user speaks 100ms after the naive estimate says we finished ==")

	instant := naiveEnd.Add(100 * time.Millisecond)
	state := tl.StateAt(instant)

	fmt.Printf("  naive verdict:         playback finished, so this is a new turn\n")
	fmt.Printf("  reconstructed verdict: IsPlaying=%v\n", state.IsPlaying)

	if state.HasPosition() {
		fmt.Printf("  the agent was interrupted in chunk %d, %v in, with %v left to say\n",
			state.Chunk.Index, state.Offset.Round(time.Millisecond), state.Remaining.Round(time.Millisecond))
	}

	fmt.Println()
	fmt.Println("== where did synthesis fall behind? ==")

	for _, gap := range tl.Gaps() {
		fmt.Printf("  stalled %v after chunk %d (at %v into the stream)\n",
			gap.Duration, gap.AfterIndex, gap.StartedAt.Sub(start))
	}

	stats := tl.Stats()
	ratio := float64(stats.GapTime) / float64(stats.Audio) * 100

	fmt.Println()
	fmt.Printf("  audio %v, stalled %v, gaps %d\n", stats.Audio, stats.GapTime, stats.Gaps)
	fmt.Printf("  the listener heard %.0f%% stutter relative to speech\n", ratio)
}
