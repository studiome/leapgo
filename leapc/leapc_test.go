package leapc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/studiome/leapgo"
	"github.com/studiome/leapgo/mock"
)

// TestShimLayoutMatches is the guard on the whole binding.
//
// LeapC.h is #pragma pack(1) and cgo is not, so LeapC's own structs disagree
// across the language boundary. The shim exists to keep them in C; the structs
// it hands to Go are the only ones that cross, and if the two compilers ever
// lay them out differently, every frame read through them is silently wrong.
func TestShimLayoutMatches(t *testing.T) {
	for _, s := range ShimSizes() {
		if !s.Agrees() {
			t.Errorf("sizeof(%s): C = %d, Go = %d", s.Name, s.InC, s.InGo)
		}
	}
}

// TestLeapCStructsStillDisagree documents why the shim exists. It does not
// fail if the mismatch goes away — a future SDK or toolchain could fix it —
// but it does say so, rather than leaving the reasoning in the comments
// quietly obsolete.
func TestLeapCStructsStillDisagree(t *testing.T) {
	var mismatched []string
	for _, s := range LeapCSizes() {
		if !s.Agrees() {
			mismatched = append(mismatched, s.Name)
			t.Logf("%s: C = %d, Go = %d", s.Name, s.InC, s.InGo)
		}
	}
	if len(mismatched) == 0 {
		t.Log("every LeapC struct now agrees across cgo; the packing mismatch " +
			"the shim works around may be gone, and the shim could be simplified")
		return
	}
	// The one that matters most: hand data is what every frame carries.
	for _, s := range LeapCSizes() {
		if s.Name == "LEAP_HAND" && s.Agrees() {
			t.Log("LEAP_HAND now agrees, though other structs still do not")
		}
	}
}

func TestParseMockPolicy(t *testing.T) {
	cases := []struct {
		raw  string
		want MockPolicy
		ok   bool
	}{
		{"off", MockOff, true},
		{"disabled", MockOff, true},
		{"0", MockOff, true},
		{"auto", MockAuto, true},
		{"whennodevice", MockAuto, true},
		{"WhenNoDevice", MockAuto, true},
		{"  AUTO  ", MockAuto, true},
		{"always", MockAlways, true},
		{"on", MockAlways, true},
		{"1", MockAlways, true},
		{"", MockOff, false},
		{"yes", MockOff, false},
	}
	for _, tc := range cases {
		got, ok := ParseMockPolicy(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseMockPolicy(%q) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMockFromEnv(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want MockPolicy
	}{
		{"unset", nil, MockOff},
		{"recognised", map[string]string{MockEnv: "always"}, MockAlways},
		{"unrecognised falls back to off", map[string]string{MockEnv: "maybe"}, MockOff},
		{"empty falls back to off", map[string]string{MockEnv: ""}, MockOff},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(key string) (string, bool) {
				v, ok := tc.env[key]
				return v, ok
			}
			if got := mockFromEnv(lookup); got != tc.want {
				t.Errorf("mockFromEnv = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestFallbackRules pins the branching that decides when synthetic frames may
// stand in for a device. The important half is the negative one: under MockOff
// nothing ever falls back, which is what keeps a release build from streaming
// fake hands.
func TestFallbackRules(t *testing.T) {
	noDevice := leapgo.ErrNoDevice
	openFailed := leapgo.NewResultError("LeapOpenDevice", 0xE7010005) // CannotOpenDevice
	unrelated := errors.New("something else")

	for _, tc := range []struct {
		policy     MockPolicy
		immediate  bool
		onOpenFail bool
		onNoDevice bool
		onOpenErr  bool
		onOther    bool
	}{
		{MockOff, false, false, false, false, false},
		{MockAuto, false, true, true, true, false},
		{MockAlways, true, false, false, false, false},
	} {
		t.Run(tc.policy.String(), func(t *testing.T) {
			if got := startsMockImmediately(tc.policy); got != tc.immediate {
				t.Errorf("startsMockImmediately = %v, want %v", got, tc.immediate)
			}
			if got := fallsBackOnOpenFailure(tc.policy); got != tc.onOpenFail {
				t.Errorf("fallsBackOnOpenFailure = %v, want %v", got, tc.onOpenFail)
			}
			if got := fallsBackOnError(tc.policy, noDevice); got != tc.onNoDevice {
				t.Errorf("fallsBackOnError(ErrNoDevice) = %v, want %v", got, tc.onNoDevice)
			}
			if got := fallsBackOnError(tc.policy, openFailed); got != tc.onOpenErr {
				t.Errorf("fallsBackOnError(CannotOpenDevice) = %v, want %v", got, tc.onOpenErr)
			}
			if got := fallsBackOnError(tc.policy, unrelated); got != tc.onOther {
				t.Errorf("fallsBackOnError(other) = %v, want %v", got, tc.onOther)
			}
		})
	}
}

// TestResultErrorMapsToSentinels checks that a raw eLeapRS reaches callers as
// something errors.Is can match, so consumers never have to know the codes.
func TestResultErrorMapsToSentinels(t *testing.T) {
	cases := []struct {
		code     uint32
		sentinel error
	}{
		{0xE2010005, leapgo.ErrNotConnected}, // NotConnected
		{0xE2010006, leapgo.ErrNotConnected}, // HandshakeIncomplete
		{0xE201000A, leapgo.ErrNotConnected}, // UnexpectedClosed
		{0xE7010005, leapgo.ErrNoDevice},     // CannotOpenDevice
		{0xE7010002, leapgo.ErrNoDevice},     // NotAvailable
		{0xE7010006, leapgo.ErrUnsupported},  // Unsupported
	}
	for _, tc := range cases {
		err := leapgo.NewResultError("LeapPollConnection", tc.code)
		if !errors.Is(err, tc.sentinel) {
			t.Errorf("errors.Is(%v, %v) = false", err, tc.sentinel)
		}
	}
	if errors.Is(leapgo.NewResultError("x", 0xE2010004), leapgo.ErrNotConnected) {
		t.Error("Timeout should not match ErrNotConnected")
	}
}

// TestMockAlwaysNeverTouchesLeapC exercises the whole Conn surface with the
// policy that must not call into the C library at all, so it passes on a
// machine with no device attached.
func TestMockAlwaysNeverTouchesLeapC(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := Open(ctx, WithMock(MockAlways), WithScenario(mock.Pinch))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if !conn.Mocked() {
		t.Error("Mocked() = false under MockAlways")
	}

	select {
	case frame, ok := <-conn.Frames():
		if !ok {
			t.Fatal("frames channel closed")
		}
		if _, ok := frame.Right(); !ok {
			t.Error("pinch scenario produced no right hand")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no frame within 2s")
	}

	if device, ok := conn.Device(); !ok || device.Serial == "" {
		t.Errorf("Device() = %+v, %v; want a pseudo device", device, ok)
	}
	if status := conn.CurrentStatus(); !status.Mocked || !status.Connected {
		t.Errorf("CurrentStatus() = %+v; want connected and mocked", status)
	}
	// These are no-ops while mocked, but they must not error or panic.
	if err := conn.SetTrackingMode(leapgo.ModeScreenTop); err != nil {
		t.Errorf("SetTrackingMode: %v", err)
	}
	if err := conn.SetBackgroundFrames(true); err != nil {
		t.Errorf("SetBackgroundFrames: %v", err)
	}
	if _, err := conn.Version(ClientLibrary); err != nil {
		t.Errorf("Version: %v", err)
	}
}

// TestCloseIsIdempotentAndClosesChannels: ranging over Frames must terminate,
// and a double Close must not panic on an already-closed channel.
func TestCloseIsIdempotentAndClosesChannels(t *testing.T) {
	conn, err := Open(context.Background(), WithMock(MockAlways))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Errorf("first Close: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range conn.Frames() {
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Frames() did not close")
	}
}

// TestContextCancellationStops checks the other way a tracker ends.
func TestContextCancellationStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	conn, err := Open(ctx, WithMock(MockAlways))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	cancel()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-conn.Frames():
			if !ok {
				return // channel drained and closed, which is the point
			}
		case <-deadline:
			t.Fatal("Frames() did not close after the context was cancelled")
		}
	}
}
