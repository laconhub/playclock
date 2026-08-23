package playclock

import "time"

// State describes what the client is doing at one instant, as reconstructed
// from the chunks the server sent.
type State struct {
	// IsPlaying reports whether the stream is still in flight at the client.
	//
	// It means "playback has not finished", not "a speaker is moving right now".
	// The distinction shows up twice: it stays true across a stall, where the
	// client has run dry but more audio is already on the way, and through the
	// tail buffer, where the reconstructed timeline has run out but the server's
	// view is always early. Both are cases where an utterance is still ongoing,
	// which is what a caller deciding "was that an interruption" needs to know.
	IsPlaying bool

	// Chunk is the chunk being played, or nil when no position can be given.
	//
	// A nil Chunk alongside IsPlaying means playback is ongoing but unlocatable:
	// the instant fell in a stall between chunks, or inside the tail buffer past
	// the reconstructed end. Naming a chunk in either case would be a guess.
	// Callers that resume from a position must check this field rather than
	// branch on IsPlaying alone.
	Chunk *Chunk

	// Offset is how far into Chunk the instant falls. It is zero when Chunk is
	// nil.
	Offset time.Duration

	// Remaining is how long until the reconstructed timeline ends, excluding the
	// tail buffer. It counts stalls still to come, not just audio, because a
	// chunk that has not arrived yet delays the end by the time it keeps the
	// client waiting. It is zero once the timeline has run out.
	Remaining time.Duration
}

// HasPosition reports whether the state names the chunk being played.
//
// It is shorthand for a nil check on Chunk, and reads better at a call site
// deciding whether a resume point is available.
func (s State) HasPosition() bool {
	return s.Chunk != nil
}

// Stats summarizes a timeline, mainly to answer whether the generator kept up
// with realtime.
type Stats struct {
	// Chunks counts the chunks contributing audible time.
	Chunks int

	// Audio is the total playable duration of those chunks.
	Audio time.Duration

	// Gaps counts the stalls where the client ran out of audio.
	Gaps int

	// GapTime is the total time the client spent waiting for audio. Compared
	// against Audio it says how much of the stream was stutter: a ratio that
	// climbs means synthesis is falling behind playback.
	GapTime time.Duration

	// StartedAt is when the first chunk was sent, zero for an empty timeline.
	StartedAt time.Time

	// EndsAt is the reconstructed end of playback, excluding the tail buffer.
	EndsAt time.Time
}

// Elapsed reports the wall-clock span the stream occupies, which is the audible
// time plus every stall within it.
func (s Stats) Elapsed() time.Duration {
	if s.StartedAt.IsZero() {
		return 0
	}

	return s.EndsAt.Sub(s.StartedAt)
}
