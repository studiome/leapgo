// Package leapgo describes hand tracking from an Ultraleap device.
//
// This package holds the value types and the [Tracker] interface only. It has
// no cgo and no dependency on the Ultraleap SDK, so it builds and tests
// anywhere — including CI runners with no Ultraleap installation. The two
// implementations live alongside it:
//
//   - [github.com/studiome/leapgo/leapc] talks to a real device through the
//     LeapC library. It needs the SDK and uses cgo.
//   - [github.com/studiome/leapgo/mock] streams synthetic hands. Pure Go.
//
// # Consuming frames
//
// A tracker delivers frames on a channel, so the usual shape is a range loop:
//
//	conn, err := leapc.Open(ctx)
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//
//	for frame := range conn.Frames() {
//		if hand, ok := frame.Right(); ok {
//			fmt.Println(hand.Palm.Position, hand.PinchStrength)
//		}
//	}
//
// The loop ends when the tracker is closed or its context is cancelled.
// Connection changes and recoverable failures arrive on two further channels,
// [Tracker.Status] and [Tracker.Errors], which a select can watch alongside
// the frames.
//
// Frames are dropped rather than queued without bound when a consumer falls
// behind, so hand tracking at 120 Hz cannot stall on a slow renderer. See
// [Stream] for the details and [Tracker.Dropped] for the count.
//
// # Coordinate system
//
// Positions are millimetres relative to the tracking origin, which is the
// centre of the device. X is positive toward the user's right, Y positive
// upward, and Z positive toward the user.
//
// # Licence
//
// The MIT licence on this repository covers the Go source here and nothing
// else. Hand tracking itself is performed by Ultraleap's proprietary software,
// which this module links against but does not redistribute. See the NOTICE
// file for what that means for a program built on leapgo.
package leapgo
