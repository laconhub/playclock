package playclock

import "time"

// DefaultTailBuffer is the tail buffer applied when none is configured.
//
// It covers a typical one-way network hop plus a client's decode and playback
// buffering. Deployments where the client sits further from the server, or
// buffers more aggressively, should raise it — see [WithTailBuffer] for the
// cost of doing so.
const DefaultTailBuffer = 800 * time.Millisecond

// Option customizes a [Timeline].
type Option func(*Timeline)

// WithTailBuffer sets how far past the reconstructed end of playback the
// timeline keeps reporting that sound is audible.
//
// The window compensates for the hop the server cannot observe: transit to the
// client, then its decode and playback buffers. The trade is direct. Too small
// and the tail of an utterance is treated as finished while the client is still
// speaking it, so a barge-in there is missed. Too large and ordinary speech
// after playback really ended is mistaken for an interruption.
//
// Only the upper edge moves. The server's estimate errs early and never late,
// so extending the window backwards would correct an error that cannot occur.
//
// A non-positive duration disables the window, making playback end exactly when
// the reconstructed timeline does.
func WithTailBuffer(d time.Duration) Option {
	return func(t *Timeline) {
		if d < 0 {
			d = 0
		}

		t.tailBuffer = d
	}
}

// WithNowFunc overrides the clock used by [Timeline.State] and by [Timeline.Append]
// when no send time is supplied. It exists so tests can drive time
// deterministically.
func WithNowFunc(now func() time.Time) Option {
	return func(t *Timeline) {
		if now != nil {
			t.now = now
		}
	}
}
