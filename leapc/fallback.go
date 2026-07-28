package leapc

import (
	"context"
	"time"

	"github.com/studiome/leapgo/mock"
)

// startMock brings up the synthetic source and relays its frames onto this
// connection's own channels, so a consumer sees no difference between mocked
// and real delivery.
//
// Only frames are relayed. The mock's own status is not forwarded, because it
// would claim a connection this Conn may not have; the status published here is
// the combined one from CurrentStatus, which reports the real connection state
// with Mocked set.
func (c *Conn) startMock(ctx context.Context) {
	c.mockMu.Lock()
	if c.mockSrv != nil {
		c.mockMu.Unlock()
		return
	}
	srv := mock.Start(ctx,
		mock.WithScenario(c.scenario),
		mock.WithBuffer(cap(c.Stream.Frames())),
	)
	relay := make(chan struct{})
	c.mockSrv = srv
	c.mockRelay = relay
	c.mockMu.Unlock()

	go func() {
		defer close(relay)
		for frame := range srv.Frames() {
			c.SendFrame(frame)
		}
	}()

	c.publishStatus()
}

// stopMock shuts the synthetic source down, if one is running, and waits for
// its relay to drain. Safe to call when there is no mock.
func (c *Conn) stopMock() {
	c.mockMu.Lock()
	srv, relay := c.mockSrv, c.mockRelay
	c.mockSrv, c.mockRelay = nil, nil
	c.mockMu.Unlock()
	if srv == nil {
		return
	}
	srv.Close()
	<-relay
	c.publishStatus()
}

// maybeFallBack starts the mock if the policy says err means there is no usable
// device. It does nothing under MockOff, which is what keeps a release build
// from ever streaming synthetic frames.
func (c *Conn) maybeFallBack(ctx context.Context, err error) {
	if !fallsBackOnError(c.policy, err) {
		return
	}
	c.startMock(ctx)
}

// fallbackAfter covers the case no error ever reports: a connection that
// succeeds and then produces nothing, because the device is slow to start or
// because the device event never arrives at all. If no real frame has landed by
// the deadline, the mock fills in — and the first real frame that does arrive
// stops it again, from the poll loop.
func (c *Conn) fallbackAfter(ctx context.Context, after time.Duration) {
	timer := time.NewTimer(after)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	if c.sawRealFrame.Load() {
		return
	}
	c.startMock(ctx)
}

// SetScenario changes which synthetic scenario is streamed while mocked, and
// which one a later fallback will start with.
func (c *Conn) SetScenario(scenario mock.Scenario) {
	c.mockMu.Lock()
	defer c.mockMu.Unlock()
	c.scenario = scenario
	if c.mockSrv != nil {
		c.mockSrv.SetScenario(scenario)
	}
}

// Mocked reports whether the frames now arriving are synthetic.
func (c *Conn) Mocked() bool {
	c.mockMu.Lock()
	defer c.mockMu.Unlock()
	return c.mockSrv != nil
}

// Policy reports the mock policy this connection was opened with.
func (c *Conn) Policy() MockPolicy { return c.policy }
