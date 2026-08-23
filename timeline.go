package playclock

import (
	"slices"
	"sync"
	"time"
)

// Timeline reconstructs client-side playback from the chunks a server sent.
//
// A Timeline is safe for concurrent use: the goroutine streaming audio can
// record chunks while another asks what the client is doing.
type Timeline struct {
	mu     sync.RWMutex
	chunks []Chunk

	// startedAt anchors the timeline. It is the send time of the earliest chunk,
	// which is the closest observable proxy for when the client began playing.
	startedAt time.Time

	// nextIndex is the index Append assigns to the next chunk.
	nextIndex int

	tailBuffer time.Duration
	now        func() time.Time
}

// New returns an empty Timeline.
//
// The zero-argument form is the common case: record chunks as they are sent and
// ask for the state when it matters.
func New(opts ...Option) *Timeline {
	timeline := &Timeline{
		chunks:     []Chunk{},
		tailBuffer: DefaultTailBuffer,
		now:        time.Now,
	}

	for _, opt := range opts {
		opt(timeline)
	}

	return timeline
}

// Append records a chunk at the end of the stream, assigning it the next index.
//
// Pass the moment the chunk was handed to the client as sentAt; a zero value is
// replaced with the current time. This is the method to use when chunks are
// produced in order, which is the usual case.
func (t *Timeline) Append(sentAt time.Time, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	chunk := Chunk{
		Index:    t.nextIndex,
		SentAt:   sentAt,
		Duration: d,
	}
	if chunk.SentAt.IsZero() {
		chunk.SentAt = t.now()
	}

	t.insertLocked(chunk)
}

// Insert records a chunk at the position its Index names.
//
// Use it when chunks may reach the recorder out of order, which happens when
// each is produced by its own goroutine. Order matters to the reconstruction:
// the timeline advances chunk by chunk, so a chunk placed in the wrong slot
// mixes up which stalls precede which audio.
//
// Recording the same index twice replaces the earlier chunk.
func (t *Timeline) Insert(c Chunk) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if c.SentAt.IsZero() {
		c.SentAt = t.now()
	}

	t.insertLocked(c)
}

// insertLocked places a chunk in index order. The caller must hold t.mu.
func (t *Timeline) insertLocked(c Chunk) {
	if c.Index >= t.nextIndex {
		t.nextIndex = c.Index + 1
	}

	if t.startedAt.IsZero() || c.SentAt.Before(t.startedAt) {
		t.startedAt = c.SentAt
	}

	pos, found := slices.BinarySearchFunc(t.chunks, c, func(a, b Chunk) int {
		return a.Index - b.Index
	})
	if found {
		t.chunks[pos] = c

		return
	}

	t.chunks = slices.Insert(t.chunks, pos, c)
}

// Reset clears the timeline so the next chunk starts a new stream.
//
// Call it between utterances. Without a reset the previous stream's chunks keep
// anchoring the cursor, and the new stream is reconstructed as though it were a
// continuation of the old one.
func (t *Timeline) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.chunks = t.chunks[:0]
	t.startedAt = time.Time{}
	t.nextIndex = 0
}

// Len reports how many chunks have been recorded, including any with a
// non-positive duration.
func (t *Timeline) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return len(t.chunks)
}

// State reports what the client is doing now.
func (t *Timeline) State() State {
	return t.StateAt(t.now())
}

// StateAt reports what the client was doing at an instant.
//
// Taking the instant as a parameter keeps a decision self-consistent: a caller
// that asks several questions about the same moment — is playback ongoing,
// where did it stop, how much was left — gets answers drawn from one point in
// time rather than from several slightly different ones.
func (t *Timeline) StateAt(at time.Time) State {
	t.mu.RLock()
	defer t.mu.RUnlock()

	cursor, ok := t.startCursorLocked()
	if !ok {
		return State{}
	}

	if at.Before(cursor) {
		// The instant precedes the stream; nothing has been played yet.
		return State{}
	}

	var (
		playing *Chunk
		offset  time.Duration
	)

	// One walk serves both answers. The cursor has to reach the end of the
	// stream regardless, because stalls after the instant push the end later and
	// therefore change how much audio is left.
	for i := range t.chunks {
		chunk := t.chunks[i]
		if !chunk.IsValid() {
			continue
		}

		// A chunk that arrives after the previous one finished playing leaves the
		// client with nothing to play in between, so the timeline resumes at the
		// arrival rather than continuing from the previous chunk.
		if chunk.SentAt.After(cursor) {
			cursor = chunk.SentAt
		}

		start := cursor
		cursor = cursor.Add(chunk.Duration)

		if playing == nil && at.Before(cursor) {
			// Copy rather than hand out a pointer into the backing array: the
			// caller reads State after the lock is dropped, and a concurrent
			// Append may shift elements in place.
			found := chunk
			playing = &found
			offset = at.Sub(start)

			if offset < 0 {
				// The instant precedes this chunk, which happens when it falls in a
				// stall: the client is between chunks, not inside one.
				playing = nil
				offset = 0
			}
		}
	}

	if playing != nil {
		return State{
			IsPlaying: true,
			Chunk:     playing,
			Offset:    offset,
			Remaining: cursor.Sub(at),
		}
	}

	if at.Before(cursor) {
		// Inside a stall: the client has run dry but more audio is already on the
		// way, so playback is ongoing without a position to report.
		return State{IsPlaying: true, Remaining: cursor.Sub(at)}
	}

	// Past the reconstructed end. Sound may still be audible for the length of
	// the tail buffer, but the position would be a guess, so none is given.
	//
	// The interval is half-open, matching how a chunk boundary is resolved: an
	// instant landing exactly on an edge belongs to what follows it, so the end
	// of the timeline is the first instant that is no longer playing.
	if at.Before(cursor.Add(t.tailBuffer)) {
		return State{IsPlaying: true}
	}

	return State{}
}

// EndsAt reports when playback is reconstructed to finish, excluding the tail
// buffer. It returns the zero time for a timeline with no playable audio.
func (t *Timeline) EndsAt() time.Time {
	t.mu.RLock()
	defer t.mu.RUnlock()

	cursor, ok := t.endCursorLocked()
	if !ok {
		return time.Time{}
	}

	return cursor
}

// Gaps reports the stalls where the client ran out of audio, in stream order.
//
// The result is a fresh slice; callers may retain and modify it.
func (t *Timeline) Gaps() []Gap {
	t.mu.RLock()
	defer t.mu.RUnlock()

	cursor, ok := t.startCursorLocked()
	if !ok {
		return []Gap{}
	}

	gaps := []Gap{}
	previous := -1

	for _, chunk := range t.chunks {
		if !chunk.IsValid() {
			continue
		}

		if previous >= 0 && chunk.SentAt.After(cursor) {
			gaps = append(gaps, Gap{
				AfterIndex: previous,
				StartedAt:  cursor,
				Duration:   chunk.SentAt.Sub(cursor),
			})
		}

		if chunk.SentAt.After(cursor) {
			cursor = chunk.SentAt
		}

		cursor = cursor.Add(chunk.Duration)
		previous = chunk.Index
	}

	return gaps
}

// Stats summarizes the timeline.
func (t *Timeline) Stats() Stats {
	gaps := t.Gaps()

	t.mu.RLock()
	defer t.mu.RUnlock()

	stats := Stats{
		Gaps:      len(gaps),
		StartedAt: t.startedAt,
	}

	for _, chunk := range t.chunks {
		if !chunk.IsValid() {
			continue
		}

		stats.Chunks++
		stats.Audio += chunk.Duration
	}

	for _, gap := range gaps {
		stats.GapTime += gap.Duration
	}

	if cursor, ok := t.endCursorLocked(); ok {
		stats.EndsAt = cursor
	}

	return stats
}

// startCursorLocked returns the timeline anchor, reporting false when no chunk
// carries playable audio. The caller must hold t.mu.
func (t *Timeline) startCursorLocked() (time.Time, bool) {
	if t.startedAt.IsZero() {
		return time.Time{}, false
	}

	for _, chunk := range t.chunks {
		if chunk.IsValid() {
			return t.startedAt, true
		}
	}

	return time.Time{}, false
}

// endCursorLocked advances the cursor through every chunk and returns where
// playback ends. The caller must hold t.mu.
func (t *Timeline) endCursorLocked() (time.Time, bool) {
	cursor, ok := t.startCursorLocked()
	if !ok {
		return time.Time{}, false
	}

	for _, chunk := range t.chunks {
		if !chunk.IsValid() {
			continue
		}

		if chunk.SentAt.After(cursor) {
			cursor = chunk.SentAt
		}

		cursor = cursor.Add(chunk.Duration)
	}

	return cursor, true
}
