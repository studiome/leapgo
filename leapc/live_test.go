package leapc

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/studiome/leapgo"
)

// Live tests need the Ultraleap tracking service running and a device attached.
// They skip themselves when either is missing, so "go test ./..." passes on a
// machine that has the SDK installed but nothing plugged in. Skip them
// explicitly with -short.

const liveTimeout = 5 * time.Second

// openLive returns a connection that has reached a device, or skips.
func openLive(t *testing.T) *Conn {
	t.Helper()
	if testing.Short() {
		t.Skip("live device test skipped in -short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	t.Cleanup(cancel)

	conn, err := Open(ctx, WithMock(MockOff))
	if err != nil {
		t.Skipf("no tracking service: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	deadline := time.After(liveTimeout)
	for {
		select {
		case status, ok := <-conn.Status():
			if !ok {
				t.Skip("connection closed before a device appeared")
			}
			if status.Connected && status.Device != nil {
				return conn
			}
		case err := <-conn.Errors():
			if errors.Is(err, leapgo.ErrNoDevice) {
				t.Skipf("no device attached: %v", err)
			}
		case <-deadline:
			t.Skip("no device within the timeout; is the service running?")
		}
	}
}

// TestLiveDeviceInfo checks the two-call serial protocol in the shim actually
// returns a serial, which is the part most likely to be silently wrong.
func TestLiveDeviceInfo(t *testing.T) {
	conn := openLive(t)

	device, ok := conn.Device()
	if !ok {
		t.Fatal("Device() reported none after a device status")
	}
	if device.Serial == "" {
		t.Error("device serial is empty")
	}
	t.Logf("device %+v", device)

	// A Leap Motion Controller 2 reports zeroes for FOV and range while still
	// reporting a serial and a baseline, so only the impossible is an error.
	if device.HorizontalFOV < 0 || device.VerticalFOV < 0 {
		t.Errorf("negative field of view: %+v", device)
	}
}

func TestLiveVersions(t *testing.T) {
	conn := openLive(t)

	for _, part := range []struct {
		name string
		part VersionPart
	}{
		{"client library", ClientLibrary},
		{"client protocol", ClientProtocol},
		{"server library", ServerLibrary},
		{"server protocol", ServerProtocol},
	} {
		version, err := conn.Version(part.part)
		if err != nil {
			t.Errorf("Version(%s): %v", part.name, err)
			continue
		}
		t.Logf("%s: %s", part.name, version)
	}

	// This package links libLeapC.6, so anything else means the wrong library
	// got loaded and the struct layouts the shim assumes may not hold.
	client, err := conn.Version(ClientLibrary)
	if err != nil {
		t.Fatalf("Version(client library): %v", err)
	}
	if client.Major != 6 {
		t.Errorf("client library major = %d, want 6", client.Major)
	}
}

// TestLiveFrames checks that real frames arrive and carry plausible values.
//
// Hands are only inspected if some happen to be over the device; a run with an
// empty field of view still verifies the frame header, the rate, and that the
// poll loop keeps up.
func TestLiveFrames(t *testing.T) {
	conn := openLive(t)

	var (
		frames   int
		withHand int
		lastID   int64 = -1
		deadline       = time.After(3 * time.Second)
	)
	for frames < 100 {
		select {
		case frame, ok := <-conn.Frames():
			if !ok {
				t.Fatal("frames channel closed early")
			}
			frames++

			if lastID >= 0 && frame.ID <= lastID {
				t.Errorf("frame id went backwards: %d after %d", frame.ID, lastID)
			}
			lastID = frame.ID

			if frame.Rate < 0 || frame.Rate > 1000 {
				t.Errorf("implausible frame rate %v", frame.Rate)
			}
			if frame.Timestamp <= 0 {
				t.Errorf("frame timestamp = %v, want positive", frame.Timestamp)
			}
			if len(frame.Hands) > 2 {
				t.Errorf("%d hands in one frame", len(frame.Hands))
			}
			for _, hand := range frame.Hands {
				withHand++
				checkHand(t, hand)
			}

		case <-deadline:
			if frames == 0 {
				t.Fatal("no frames in 3s from a connected device")
			}
			t.Logf("%d frames before the deadline", frames)
			return
		}
	}
	t.Logf("%d frames, %d hand observations, %d dropped", frames, withHand, conn.Dropped())
	if withHand == 0 {
		t.Log("no hands were over the device, so the hand fields went unchecked")
	}
}

// checkHand asserts what must hold for any real hand. It is deliberately loose:
// the point is to catch a shim that reads the wrong offsets, which produces
// wild values, not to second-guess the tracking.
func checkHand(t *testing.T, hand leapgo.Hand) {
	t.Helper()

	if hand.Type != leapgo.Left && hand.Type != leapgo.Right {
		t.Errorf("hand type = %v", hand.Type)
	}
	if hand.PinchStrength < 0 || hand.PinchStrength > 1 {
		t.Errorf("pinch strength = %v, want 0..1", hand.PinchStrength)
	}
	if hand.GrabStrength < 0 || hand.GrabStrength > 1 {
		t.Errorf("grab strength = %v, want 0..1", hand.GrabStrength)
	}
	if hand.Confidence < 0 || hand.Confidence > 1 {
		t.Errorf("confidence = %v, want 0..1", hand.Confidence)
	}

	// A hand within tracking range is under a metre from the device in every
	// axis. Reading from the wrong offset gives values far outside that.
	if hand.Palm.Position.Len() > 1000 {
		t.Errorf("palm %v is more than a metre from the device", hand.Palm.Position)
	}
	if isNaNVec(hand.Palm.Position) || isNaNVec(hand.Palm.Normal) {
		t.Errorf("NaN in palm data: %+v", hand.Palm)
	}

	// The palm normal and direction come off the tracking as unit vectors.
	closeToOne(t, "palm normal length", hand.Palm.Normal.Len())
	closeToOne(t, "palm direction length", hand.Palm.Direction.Len())
	closeToOne(t, "palm orientation norm", quatNorm(hand.Palm.Orientation))

	names := [5]string{"thumb", "index", "middle", "ring", "pinky"}
	for i, finger := range hand.Fingers() {
		if finger.ID != int32(i) {
			t.Errorf("%s finger id = %d, want %d", names[i], finger.ID, i)
		}
		for b, bone := range finger.Bones() {
			// The thumb's metacarpal is zero-length in the Ultraleap model;
			// every other bone is a real finger bone, so tens of millimetres.
			if i == 0 && b == 0 {
				continue
			}
			if length := bone.Length(); length <= 0 || length > 120 {
				t.Errorf("%s bone %d length = %v mm", names[i], b, length)
			}
			closeToOne(t, names[i]+" bone rotation norm", quatNorm(bone.Rotation))
		}
	}

	if length := hand.Arm.Length(); length < 100 || length > 500 {
		t.Errorf("forearm length = %v mm", length)
	}
}

func closeToOne(t *testing.T, what string, got float32) {
	t.Helper()
	if math.Abs(float64(got)-1) > 0.05 {
		t.Errorf("%s = %v, want about 1", what, got)
	}
}

func quatNorm(q leapgo.Quat) float32 {
	return float32(math.Sqrt(float64(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)))
}

func isNaNVec(v leapgo.Vec3) bool {
	return math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z))
}

// TestLiveSetTrackingMode and TestLiveBackgroundFrames check that the two
// setters reach the service without error. Their effect is asynchronous and
// user-vetoable, so there is nothing to assert beyond that.
func TestLiveSetTrackingMode(t *testing.T) {
	conn := openLive(t)
	for _, mode := range []leapgo.TrackingMode{leapgo.ModeScreenTop, leapgo.ModeHeadMounted, leapgo.ModeDesktop} {
		if err := conn.SetTrackingMode(mode); err != nil {
			t.Errorf("SetTrackingMode(%v): %v", mode, err)
		}
	}
	if err := conn.SetTrackingMode(leapgo.ModeUnknown); err == nil {
		t.Error("SetTrackingMode(ModeUnknown) should fail")
	}
}

func TestLiveBackgroundFrames(t *testing.T) {
	conn := openLive(t)
	if err := conn.SetBackgroundFrames(true); err != nil {
		t.Errorf("SetBackgroundFrames(true): %v", err)
	}
	if err := conn.SetBackgroundFrames(false); err != nil {
		t.Errorf("SetBackgroundFrames(false): %v", err)
	}
}
