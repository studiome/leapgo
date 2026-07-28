package leapgo

import (
	"sync"
	"sync/atomic"
)

// DefaultFrameBuffer is how many frames a [Stream] holds before it starts
// dropping. A Leap Motion Controller 2 runs at about 120 Hz, so four frames is
// roughly 33 ms of slack for the consumer.
const DefaultFrameBuffer = 4

const (
	errorBuffer  = 8
	statusBuffer = 8
)

// Stream is the channel plumbing behind a [Tracker].
//
// Embed it to implement Tracker: it supplies Frames, Errors, Status, Dropped,
// and Close, leaving the implementation to push values in with SendFrame,
// SendError, and SendStatus.
//
// Sends never block. That matters because the caller is usually a poll loop
// that must get back to the device before the next frame, so a slow consumer
// must not be able to stall it:
//
//   - Frames are dropped when the buffer is full, and counted by Dropped. The
//     newest frame is the one discarded, so what a slow consumer does read
//     stays contiguous.
//   - Errors are likewise dropped newest-first, keeping the earliest — usually
//     the most diagnostic — failure.
//   - Statuses drop oldest-first instead, because Status is level-triggered:
//     the newest one is the current state and must not be lost.
//
// A Stream is safe for concurrent use.
type Stream struct {
	frames  chan Frame
	errs    chan error
	status  chan Status
	dropped atomic.Uint64

	// Held for reading during a send and for writing during Close, so that
	// closing cannot race a send on a channel that is about to disappear.
	mu     sync.RWMutex
	closed bool
}

// NewStream returns a Stream buffering buffer frames. A buffer of zero or less
// uses [DefaultFrameBuffer].
func NewStream(buffer int) *Stream {
	if buffer <= 0 {
		buffer = DefaultFrameBuffer
	}
	return &Stream{
		frames: make(chan Frame, buffer),
		errs:   make(chan error, errorBuffer),
		status: make(chan Status, statusBuffer),
	}
}

// Frames implements [Tracker].
func (s *Stream) Frames() <-chan Frame { return s.frames }

// Errors implements [Tracker].
func (s *Stream) Errors() <-chan error { return s.errs }

// Status implements [Tracker].
func (s *Stream) Status() <-chan Status { return s.status }

// Dropped implements [Tracker].
func (s *Stream) Dropped() uint64 { return s.dropped.Load() }

// SendFrame delivers f, or drops it if the buffer is full. Sending on a closed
// Stream is a no-op.
func (s *Stream) SendFrame(f Frame) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.frames <- f:
	default:
		s.dropped.Add(1)
	}
}

// SendError reports err, or drops it if the buffer is full. Sending on a closed
// Stream is a no-op.
func (s *Stream) SendError(err error) {
	if err == nil {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.errs <- err:
	default:
	}
}

// SendStatus reports st, discarding the oldest queued status to make room if
// the buffer is full. Sending on a closed Stream is a no-op.
func (s *Stream) SendStatus(st Status) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	// Bounded, because with several senders another one can take the slot this
	// one just freed. Giving up after statusBuffer attempts means the queue is
	// being refilled as fast as it drains, so the status about to be dropped is
	// already stale.
	for i := 0; i <= statusBuffer; i++ {
		select {
		case s.status <- st:
			return
		default:
		}
		select {
		case <-s.status:
			// Made room; try again.
		default:
			// Drained by a consumer in the meantime, so there is room now.
		}
	}
}

// Close implements [Tracker]. It closes all three channels, which ends any
// range over them. Calling it more than once is safe.
func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	close(s.frames)
	close(s.errs)
	close(s.status)
	return nil
}

// Closed reports whether Close has been called.
func (s *Stream) Closed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closed
}
