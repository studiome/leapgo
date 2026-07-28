package leapc

import (
	"time"

	"github.com/studiome/leapgo"
	"github.com/studiome/leapgo/mock"
)

// Option configures a [Conn].
type Option func(*config)

type config struct {
	policy   MockPolicy
	scenario mock.Scenario
	mode     leapgo.TrackingMode
	buffer   int
	fallback time.Duration
}

// WithMock sets the mock policy explicitly, overriding the [MockEnv]
// environment variable.
func WithMock(p MockPolicy) Option {
	return func(c *config) { c.policy = p }
}

// WithScenario picks which synthetic scenario the mock streams. It has no
// effect under [MockOff].
func WithScenario(s mock.Scenario) Option {
	return func(c *config) { c.scenario = s }
}

// WithTrackingMode sets the mounting position applied once the service reports
// a connection. The default is [leapgo.ModeDesktop].
func WithTrackingMode(m leapgo.TrackingMode) Option {
	return func(c *config) { c.mode = m }
}

// WithBuffer sets how many frames to hold before dropping. See [leapgo.Stream].
func WithBuffer(n int) Option {
	return func(c *config) { c.buffer = n }
}

// WithFallbackDelay sets how long [MockAuto] waits for a first real frame
// before filling in with synthetic ones. Zero disables the timer, leaving only
// the error-driven fallback. The default is two seconds.
func WithFallbackDelay(d time.Duration) Option {
	return func(c *config) { c.fallback = d }
}
