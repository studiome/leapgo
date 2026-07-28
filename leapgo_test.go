package leapgo_test

import (
	"encoding/json"
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/studiome/leapgo"
)

const eps = 1e-6

func closeTo(t *testing.T, name string, got, want, tol float32) {
	t.Helper()
	if float32(math.Abs(float64(got-want))) > tol {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func closeVec(t *testing.T, name string, got, want leapgo.Vec3, tol float32) {
	t.Helper()
	closeTo(t, name+".X", got.X, want.X, tol)
	closeTo(t, name+".Y", got.Y, want.Y, tol)
	closeTo(t, name+".Z", got.Z, want.Z, tol)
}

func TestVec3(t *testing.T) {
	a := leapgo.Vec3{X: 3, Y: 4, Z: 0}
	closeTo(t, "Len", a.Len(), 5, eps)
	closeTo(t, "Unit().Len", a.Unit().Len(), 1, eps)
	closeTo(t, "Dot", a.Dot(leapgo.Vec3{X: 1, Y: 0, Z: 0}), 3, eps)
	closeVec(t, "Cross", leapgo.Vec3{X: 1}.Cross(leapgo.Vec3{Y: 1}), leapgo.Vec3{Z: 1}, eps)
	closeTo(t, "Distance", a.Distance(leapgo.Vec3{X: 3, Y: 0, Z: 0}), 4, eps)

	// A zero vector must not produce NaN, since it reaches Unit through
	// degenerate bone directions.
	if got := (leapgo.Vec3{}).Unit(); got != (leapgo.Vec3{}) {
		t.Errorf("zero.Unit() = %v, want zero", got)
	}
}

func TestQuatRotation(t *testing.T) {
	// A quarter turn about Z takes +X to +Y.
	q := leapgo.AxisAngle(math.Pi/2, leapgo.Vec3{Z: 1})
	closeVec(t, "AxisAngle.Act", q.Act(leapgo.Vec3{X: 1}), leapgo.Vec3{Y: 1}, 1e-6)

	// Mul applies the right operand first. Taking +X: a quarter turn about Z
	// gives +Y, then a quarter turn about X gives +Z. Getting this order
	// backwards is the classic quaternion porting bug, and it produces a hand
	// that still looks like a hand.
	az := leapgo.AxisAngle(math.Pi/2, leapgo.Vec3{Z: 1})
	ax := leapgo.AxisAngle(math.Pi/2, leapgo.Vec3{X: 1})
	closeVec(t, "Mul order", ax.Mul(az).Act(leapgo.Vec3{X: 1}), leapgo.Vec3{Z: 1}, 1e-6)
	closeVec(t, "Mul reversed", az.Mul(ax).Act(leapgo.Vec3{X: 1}), leapgo.Vec3{Y: 1}, 1e-6)

	// Conjugate undoes the rotation.
	v := leapgo.Vec3{X: 1, Y: 2, Z: 3}
	closeVec(t, "Conjugate", q.Conjugate().Act(q.Act(v)), v, 1e-5)

	// An unnormalised axis is normalised for us.
	closeVec(t, "unnormalised axis",
		leapgo.AxisAngle(math.Pi/2, leapgo.Vec3{Z: 7}).Act(leapgo.Vec3{X: 1}),
		leapgo.Vec3{Y: 1}, 1e-6)
	if got := leapgo.AxisAngle(1, leapgo.Vec3{}); got != leapgo.Identity {
		t.Errorf("AxisAngle with zero axis = %v, want Identity", got)
	}
}

func TestRotationBetween(t *testing.T) {
	from := leapgo.Vec3{X: 0, Y: 1, Z: 0}

	for _, to := range []leapgo.Vec3{
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 0.15, Y: 1, Z: 0},
		{X: -0.28, Y: 1, Z: 0},
		{X: 0.55, Y: 0.65, Z: 0.45},
	} {
		q := leapgo.RotationBetween(from, to)
		closeVec(t, "RotationBetween", q.Act(from), to.Unit(), 1e-6)
	}

	if got := leapgo.RotationBetween(from, from); got != leapgo.Identity {
		t.Errorf("RotationBetween(v, v) = %v, want Identity", got)
	}

	// Antiparallel has no unique answer; any rotation that lands on -from will
	// do, but it must not be NaN. Fully curled fingers do reach this.
	opposite := leapgo.Vec3{X: 0, Y: -1, Z: 0}
	got := leapgo.RotationBetween(from, opposite).Act(from)
	closeVec(t, "antiparallel", got, opposite, 1e-5)
	if math.IsNaN(float64(got.X)) || math.IsNaN(float64(got.Y)) || math.IsNaN(float64(got.Z)) {
		t.Error("antiparallel rotation produced NaN")
	}

	if got := leapgo.RotationBetween(leapgo.Vec3{}, from); got != leapgo.Identity {
		t.Errorf("RotationBetween from zero = %v, want Identity", got)
	}
}

func TestFrameHandLookup(t *testing.T) {
	frame := leapgo.Frame{Hands: []leapgo.Hand{
		{ID: 1, Type: leapgo.Right},
		{ID: 2, Type: leapgo.Left},
	}}
	if h, ok := frame.Left(); !ok || h.ID != 2 {
		t.Errorf("Left() = %v, %v; want id 2", h.ID, ok)
	}
	if h, ok := frame.Right(); !ok || h.ID != 1 {
		t.Errorf("Right() = %v, %v; want id 1", h.ID, ok)
	}
	if _, ok := (leapgo.Frame{}).Left(); ok {
		t.Error("empty frame reported a left hand")
	}
}

func TestBoneGeometry(t *testing.T) {
	b := leapgo.Bone{
		PrevJoint: leapgo.Vec3{X: 0, Y: 0, Z: 0},
		NextJoint: leapgo.Vec3{X: 0, Y: 30, Z: 40},
	}
	closeTo(t, "Length", b.Length(), 50, eps)
	closeVec(t, "Center", b.Center(), leapgo.Vec3{Y: 15, Z: 20}, eps)
}

func TestHandTypeJSON(t *testing.T) {
	out, err := json.Marshal(leapgo.Left)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `"left"` {
		t.Errorf("marshal = %s, want \"left\"", out)
	}

	// Both spellings must decode: LeapSwift's synthesised enum Codable writes
	// the wrapped form.
	for _, raw := range []string{`"right"`, `{"right":{}}`} {
		var got leapgo.HandType
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Errorf("unmarshal %s: %v", raw, err)
		} else if got != leapgo.Right {
			t.Errorf("unmarshal %s = %v, want right", raw, got)
		}
	}

	var bad leapgo.HandType
	if err := json.Unmarshal([]byte(`"middle"`), &bad); err == nil {
		t.Error("unmarshalling an unknown hand type should fail")
	}
}

func TestDurationFieldsUseMicroseconds(t *testing.T) {
	frame := leapgo.Frame{
		ID:        7,
		Timestamp: 33333 * time.Microsecond,
		Rate:      30,
		Hands:     []leapgo.Hand{{VisibleTime: 250 * time.Millisecond, Type: leapgo.Right}},
	}
	out, err := json.Marshal(frame)
	if err != nil {
		t.Fatal(err)
	}

	var wire struct {
		Timestamp int64 `json:"timestamp"`
		Hands     []struct {
			VisibleTime int64 `json:"visibleTime"`
		} `json:"hands"`
	}
	if err := json.Unmarshal(out, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Timestamp != 33333 {
		t.Errorf("timestamp = %d, want 33333 (microseconds)", wire.Timestamp)
	}
	if wire.Hands[0].VisibleTime != 250_000 {
		t.Errorf("visibleTime = %d, want 250000 (microseconds)", wire.Hands[0].VisibleTime)
	}

	var back leapgo.Frame
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back.Timestamp != frame.Timestamp {
		t.Errorf("timestamp round trip = %v, want %v", back.Timestamp, frame.Timestamp)
	}
	if back.Hands[0].VisibleTime != frame.Hands[0].VisibleTime {
		t.Errorf("visibleTime round trip = %v, want %v", back.Hands[0].VisibleTime, frame.Hands[0].VisibleTime)
	}
}

func TestEmptyFrameEncodesHandsAsArray(t *testing.T) {
	out, err := json.Marshal(leapgo.Frame{})
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(out, &wire); err != nil {
		t.Fatal(err)
	}
	if string(wire["hands"]) != "[]" {
		t.Errorf("hands = %s, want []", wire["hands"])
	}
}

func TestVecAndQuatEncodeAsArrays(t *testing.T) {
	out, err := json.Marshal(leapgo.Bone{
		PrevJoint: leapgo.Vec3{X: 1, Y: 2, Z: 3},
		Rotation:  leapgo.Quat{X: 0, Y: 0, Z: 0, W: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Prev [3]float32 `json:"previousJoint"`
		Rot  [4]float32 `json:"rotation"`
	}
	if err := json.Unmarshal(out, &wire); err != nil {
		t.Fatalf("decoding %s: %v", out, err)
	}
	if wire.Prev != [3]float32{1, 2, 3} {
		t.Errorf("previousJoint = %v", wire.Prev)
	}
	if wire.Rot != [4]float32{0, 0, 0, 1} {
		t.Errorf("rotation = %v", wire.Rot)
	}
}

// TestStreamDropsRatherThanBlocks is the property the whole design rests on:
// the poll loop must never be stalled by a slow consumer.
func TestStreamDropsRatherThanBlocks(t *testing.T) {
	s := leapgo.NewStream(2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			s.SendFrame(leapgo.Frame{ID: int64(i)})
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SendFrame blocked with nobody reading")
	}
	if got := s.Dropped(); got != 98 {
		t.Errorf("Dropped() = %d, want 98", got)
	}

	// What did survive must be the oldest, and contiguous.
	for want := int64(0); want < 2; want++ {
		if got := <-s.Frames(); got.ID != want {
			t.Errorf("buffered frame = %d, want %d", got.ID, want)
		}
	}
}

// TestStreamStatusKeepsNewest: status is level-triggered, so the current state
// must survive even when the buffer overflows.
func TestStreamStatusKeepsNewest(t *testing.T) {
	s := leapgo.NewStream(1)
	for i := 0; i < 50; i++ {
		s.SendStatus(leapgo.Status{Connected: i%2 == 0})
	}
	s.SendStatus(leapgo.Status{Connected: true, Mocked: true})

	var last leapgo.Status
	for {
		select {
		case st := <-s.Status():
			last = st
			continue
		default:
		}
		break
	}
	if !last.Connected || !last.Mocked {
		t.Errorf("last status = %+v, want the most recent one", last)
	}
}

func TestStreamCloseIsIdempotentAndSendsAreSafeAfter(t *testing.T) {
	s := leapgo.NewStream(1)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !s.Closed() {
		t.Error("Closed() = false after Close")
	}
	// Sending after close must be a no-op, not a panic on a closed channel:
	// a poll loop can still be in flight when Close lands.
	s.SendFrame(leapgo.Frame{})
	s.SendError(errors.New("late"))
	s.SendStatus(leapgo.Status{})
}

func TestStreamConcurrentSendAndClose(t *testing.T) {
	s := leapgo.NewStream(4)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				s.SendFrame(leapgo.Frame{})
				s.SendStatus(leapgo.Status{})
				s.SendError(errors.New("x"))
			}
		}()
	}
	go s.Close()
	wg.Wait()
}

func TestResultErrorMessage(t *testing.T) {
	err := leapgo.NewResultError("LeapOpenDevice", 0xE7010005)
	const want = "leapgo: LeapOpenDevice: device cannot be opened (0xe7010005)"
	if err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
	if !errors.Is(err, leapgo.ErrNoDevice) {
		t.Error("CannotOpenDevice should match ErrNoDevice")
	}
}
