package playclock

import "time"

// Chunk is one unit of audio handed to the client.
//
// The two fields the server can always supply are when the chunk left it and
// how long the chunk plays. Nothing else is needed to reconstruct the client's
// timeline, and nothing else would be trustworthy anyway.
type Chunk struct {
	// Index orders the chunk within the stream. Chunks may be recorded out of
	// order; the timeline keeps them sorted by this value.
	Index int

	// SentAt is when the server handed the chunk off. It anchors the chunk in
	// real time, which is what makes stalls visible: a chunk that arrives after
	// the previous one finished playing pushes the timeline forward.
	SentAt time.Time

	// Duration is how long the chunk plays. Chunks with a non-positive duration
	// are ignored, since they contribute no audible time.
	Duration time.Duration
}

// IsValid reports whether the chunk contributes audible time to the timeline.
func (c Chunk) IsValid() bool {
	return c.Duration > 0
}

// Gap is an interval during which the client had nothing left to play because
// the next chunk had not arrived yet.
//
// Gaps are the server-side signature of a generator that is not keeping up with
// realtime. In synthesized speech they are audible as a stutter, and they are
// the reason a naive "start plus total duration" estimate drifts.
type Gap struct {
	// AfterIndex is the index of the chunk that finished playing before the
	// next chunk arrived.
	AfterIndex int

	// StartedAt is when the client ran out of audio.
	StartedAt time.Time

	// Duration is how long the client stayed silent waiting for more audio.
	Duration time.Duration
}

// EndedAt reports when the gap closed, which is when the next chunk arrived.
func (g Gap) EndedAt() time.Time {
	return g.StartedAt.Add(g.Duration)
}
