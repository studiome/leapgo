package mock

import (
	"context"
	"sync"
	"time"

	"github.com/studiome/leapgo"
)

// Server is a synthetic source of hand tracking, with no device and no
// tracking service behind it.
//
// It implements [leapgo.Tracker], so code written against a real connection
// runs unchanged against a Server. It backs the fallback modes of
// [github.com/studiome/leapgo/leapc], and is useful on its own for previews,
// demos, and tests that need control over the exact frames delivered.
type Server struct {
	*leapgo.Stream

	rate float32

	mu        sync.Mutex
	scenario  Scenario
	recording *Recording
	loop      bool
	playIndex int
	nextID    int64
	elapsed   time.Duration

	stop     context.CancelFunc
	stopped  chan struct{}
	closeOne sync.Once
}

// Option configures a [Server].
type Option func(*config)

type config struct {
	scenario  Scenario
	rate      float32
	buffer    int
	recording *Recording
	loop      bool
}

// WithScenario selects the procedural scenario to stream. The default is
// [IdleRightHand].
func WithScenario(s Scenario) Option {
	return func(c *config) { c.scenario = s }
}

// WithFrameRate sets how many frames per second to emit. The default is
// [DefaultFrameRate].
func WithFrameRate(hz float32) Option {
	return func(c *config) { c.rate = hz }
}

// WithBuffer sets how many frames to buffer before dropping. See [leapgo.Stream].
func WithBuffer(n int) Option {
	return func(c *config) { c.buffer = n }
}

// WithRecording streams recording instead of generating frames procedurally. If
// loop is true the recording restarts after its last frame; otherwise the last
// frame repeats.
func WithRecording(r Recording, loop bool) Option {
	return func(c *config) { c.recording, c.loop = &r, loop }
}

// Start begins streaming synthetic frames and returns the running server.
//
// Streaming stops, and the channels close, when ctx is cancelled or [Server.Close]
// is called.
func Start(ctx context.Context, opts ...Option) *Server {
	cfg := config{scenario: IdleRightHand, rate: DefaultFrameRate, loop: true}
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.rate <= 0 {
		cfg.rate = DefaultFrameRate
	}

	ctx, cancel := context.WithCancel(ctx)
	s := &Server{
		Stream:    leapgo.NewStream(cfg.buffer),
		rate:      cfg.rate,
		scenario:  cfg.scenario,
		recording: cfg.recording,
		loop:      cfg.loop,
		stop:      cancel,
		stopped:   make(chan struct{}),
	}

	device := s.Device()
	s.SendStatus(leapgo.Status{Connected: true, Device: &device, Mocked: true})

	go s.run(ctx)
	return s
}

func (s *Server) run(ctx context.Context) {
	defer close(s.stopped)
	// Cancelling ctx has to close the channels, not just stop feeding them, or
	// a range over Frames would block forever after the last frame. Close is
	// idempotent, so Close doing this again afterwards costs nothing.
	defer s.Stream.Close()

	interval := time.Duration(float64(time.Second) / float64(s.rate))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	s.SendFrame(s.next())
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.SendFrame(s.next())
		}
	}
}

// next returns the frame to emit now: the next frame of the recording being
// played, if any, otherwise the next procedurally generated one.
func (s *Server) next() leapgo.Frame {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.recording != nil && len(s.recording.Frames) > 0 {
		frame := s.recording.Frames[s.playIndex]
		s.playIndex++
		if s.playIndex >= len(s.recording.Frames) {
			if s.loop {
				s.playIndex = 0
			} else {
				s.playIndex = len(s.recording.Frames) - 1
			}
		}
		return frame
	}

	frame := NewFrame(s.scenario, s.nextID, s.elapsed, s.rate)
	s.nextID++
	s.elapsed += time.Duration(float64(time.Second) / float64(s.rate))
	return frame
}

// SetScenario switches which procedural scenario is streamed, from the next
// frame on.
//
// It has no effect while a recording is playing. Call [Server.Play] with a
// freshly generated recording, or start a new server, to return to procedural
// generation.
func (s *Server) SetScenario(scenario Scenario) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scenario = scenario
}

// Play switches from procedural generation to replaying recording, from its
// first frame. If loop is true the recording restarts after its last frame;
// otherwise the last frame repeats indefinitely.
func (s *Server) Play(recording Recording, loop bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recording = &recording
	s.loop = loop
	s.playIndex = 0
}

// Inject delivers frame immediately, bypassing whatever is being streamed. The
// frame is passed through unmodified.
func (s *Server) Inject(frame leapgo.Frame) { s.SendFrame(frame) }

// InjectError reports err on the errors channel, for exercising a consumer's
// failure handling.
func (s *Server) InjectError(err error) { s.SendError(err) }

// InjectStatus reports st on the status channel.
func (s *Server) InjectStatus(st leapgo.Status) { s.SendStatus(st) }

// Device returns the pseudo device a Server reports, so code that inspects the
// connected hardware gets a plausible answer while mocked.
func (s *Server) Device() leapgo.DeviceInfo {
	return leapgo.DeviceInfo{
		Serial:        "MOCK-0000001",
		HorizontalFOV: 2.3,
		VerticalFOV:   2.0,
		Range:         600_000,
		Baseline:      40_000,
	}
}

// Close stops streaming and closes the channels. It is safe to call more than
// once, and returns only once the streaming goroutine has finished.
func (s *Server) Close() error {
	s.closeOne.Do(func() {
		s.stop()
		<-s.stopped
		s.Stream.Close()
	})
	return nil
}

var _ leapgo.Tracker = (*Server)(nil)
