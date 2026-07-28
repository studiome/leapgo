// Package mock streams synthetic hand tracking, with no device and no
// Ultraleap software involved.
//
// It is pure Go: nothing here links LeapC, so a program can be built, tested,
// and demonstrated on a machine that has no Ultraleap installation at all. That
// is also what lets the tracking-independent parts of a project run in CI.
//
// [Server] implements [github.com/studiome/leapgo.Tracker], so consuming code
// does not change:
//
//	tracker := mock.Start(ctx, mock.WithScenario(mock.Pinch))
//	defer tracker.Close()
//
//	for frame := range tracker.Frames() {
//		if hand, ok := frame.Right(); ok {
//			fmt.Println(hand.PinchStrength)
//		}
//	}
//
// Frames come from one of two places. By default they are generated
// procedurally by [NewFrame], which is a pure function of the scenario and the
// elapsed time — no clock, no randomness — so a given moment of a scenario
// always looks the same. Alternatively [Server.Play] replays a [Recording],
// which is JSON in the format LeapSwift also reads and writes.
//
// [github.com/studiome/leapgo/leapc] uses this package for its own fallback
// modes, so a program can be pointed at synthetic data without changing how it
// is written.
package mock

//go:generate go run github.com/studiome/leapgo/internal/genrecordings -dir recordings
