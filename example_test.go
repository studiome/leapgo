package leapgo_test

import (
	"context"
	"fmt"
	"time"

	"github.com/studiome/leapgo"
	"github.com/studiome/leapgo/mock"
)

// The examples use the mock tracker so they run anywhere. Swap mock.Start for
// leapc.Open and nothing else changes.

func ExampleTracker() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var tracker leapgo.Tracker = mock.Start(ctx, mock.WithScenario(mock.Pinch))
	defer tracker.Close()

	for frame := range tracker.Frames() {
		hand, ok := frame.Right()
		if !ok {
			continue
		}
		if hand.PinchStrength > 0.9 {
			fmt.Println("pinched")
			return
		}
	}
	// Output: pinched
}

// Watching all three channels at once is the usual shape for anything
// longer-lived than a demo: frames drive the work, status tells you whether to
// trust them, and errors report the problems that have nowhere to be returned.
func ExampleTracker_select() {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	tracker := mock.Start(ctx)
	defer tracker.Close()

	frames := 0
	for {
		select {
		case frame, ok := <-tracker.Frames():
			if !ok {
				fmt.Println("stopped after", frames > 0, "frames arrived")
				return
			}
			_ = frame
			frames++

		case status := <-tracker.Status():
			if status.Mocked {
				fmt.Println("frames are synthetic")
			}

		case err := <-tracker.Errors():
			fmt.Println("tracking problem:", err)
		}
	}
	// Output:
	// frames are synthetic
	// stopped after true frames arrived
}

func ExampleHand() {
	hand := mock.NewHand(leapgo.Right, 1, mock.Pose{
		Position:    leapgo.Vec3{X: 0, Y: 200, Z: 30},
		Orientation: leapgo.Identity,
		Curl:        [4]float32{0, 0, 1, 1},
		ThumbCurl:   0,
	})

	for i, finger := range hand.Fingers() {
		fmt.Printf("%d extended=%v tip=%.0f mm from palm\n",
			i, finger.Extended, finger.Tip().Distance(hand.Palm.Position))
	}
	// Output:
	// 0 extended=true tip=113 mm from palm
	// 1 extended=true tip=164 mm from palm
	// 2 extended=true tip=171 mm from palm
	// 3 extended=false tip=56 mm from palm
	// 4 extended=false tip=73 mm from palm
}
