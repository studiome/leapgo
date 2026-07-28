// Command leapdump prints hand tracking to the terminal.
//
// It is the smallest useful program built on leapgo, and doubles as a way to
// check an installation:
//
//	leapdump                  # a real device
//	leapdump -mock always     # synthetic hands, no device needed
//	leapdump -mock auto       # a device if there is one, synthetic if not
//	leapdump -record out.json # capture what arrives, for later replay
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/studiome/leapgo"
	"github.com/studiome/leapgo/leapc"
	"github.com/studiome/leapgo/mock"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("leapdump: ")

	var (
		mockFlag = flag.String("mock", "", "mock policy: off, auto, or always (default from "+leapc.MockEnv+")")
		scenario = flag.String("scenario", string(mock.IdleRightHand), "scenario to stream when mocked")
		duration = flag.Duration("for", 0, "stop after this long (0 runs until interrupted)")
		every    = flag.Duration("every", 250*time.Millisecond, "how often to print a line")
		record   = flag.String("record", "", "write the frames received to this JSON file")
	)
	flag.Parse()

	if err := run(*mockFlag, *scenario, *duration, *every, *record); err != nil {
		log.Fatal(err)
	}
}

func run(mockFlag, scenario string, duration, every time.Duration, record string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}

	opts := []leapc.Option{leapc.WithScenario(mock.Scenario(scenario))}
	if mockFlag != "" {
		policy, ok := leapc.ParseMockPolicy(mockFlag)
		if !ok {
			return fmt.Errorf("unknown mock policy %q", mockFlag)
		}
		opts = append(opts, leapc.WithMock(policy))
	}

	conn, err := leapc.Open(ctx, opts...)
	if err != nil {
		return fmt.Errorf("opening connection: %w", err)
	}
	defer conn.Close()

	// Version reports zeroes while mocked, which is not worth printing.
	if !conn.Mocked() {
		if version, err := conn.Version(leapc.ServerLibrary); err == nil {
			fmt.Printf("tracking service %s\n", version)
		}
	}

	var captured []leapgo.Frame
	frames, lastPrint := 0, time.Now()

	for {
		select {
		case status, ok := <-conn.Status():
			if !ok {
				return finish(record, captured, frames, conn.Dropped())
			}
			fmt.Printf("status: %s\n", status)

		case err, ok := <-conn.Errors():
			if !ok {
				return finish(record, captured, frames, conn.Dropped())
			}
			fmt.Fprintf(os.Stderr, "error: %v\n", err)

		case frame, ok := <-conn.Frames():
			if !ok {
				return finish(record, captured, frames, conn.Dropped())
			}
			frames++
			if record != "" {
				captured = append(captured, frame)
			}
			if time.Since(lastPrint) >= every {
				lastPrint = time.Now()
				printFrame(frame)
			}
		}
	}
}

func printFrame(frame leapgo.Frame) {
	if len(frame.Hands) == 0 {
		fmt.Printf("frame %-7d %5.1f Hz  no hands\n", frame.ID, frame.Rate)
		return
	}
	fmt.Printf("frame %-7d %5.1f Hz\n", frame.ID, frame.Rate)
	for _, hand := range frame.Hands {
		p := hand.Palm.Position
		fmt.Printf("  %-5s palm (%7.1f %7.1f %7.1f) mm  pinch %.2f  grab %.2f  extended %s\n",
			hand.Type, p.X, p.Y, p.Z, hand.PinchStrength, hand.GrabStrength, extended(hand))
	}
}

func extended(hand leapgo.Hand) string {
	names := [5]byte{'T', 'I', 'M', 'R', 'P'}
	out := make([]byte, 5)
	for i, finger := range hand.Fingers() {
		if finger.Extended {
			out[i] = names[i]
		} else {
			out[i] = '.'
		}
	}
	return string(out)
}

func finish(path string, frames []leapgo.Frame, count int, dropped uint64) error {
	fmt.Printf("\n%d frames", count)
	if dropped > 0 {
		fmt.Printf(", %d dropped", dropped)
	}
	fmt.Println()

	if path == "" || len(frames) == 0 {
		return nil
	}
	rate := frames[len(frames)-1].Rate
	if rate <= 0 {
		rate = mock.DefaultFrameRate
	}
	rec := mock.Recording{Name: "leapdump", Rate: rate, Frames: frames}
	if err := rec.WriteFile(path); err != nil {
		return err
	}
	fmt.Printf("wrote %d frames to %s\n", len(frames), path)
	return nil
}
