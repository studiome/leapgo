package leapc

import (
	"errors"
	"os"
	"strings"

	"github.com/studiome/leapgo"
)

// MockPolicy decides whether [Open] may substitute synthetic hands for a real
// device.
//
// The zero value is [MockOff], so a Conn opened without saying otherwise never
// produces synthetic frames.
type MockPolicy uint8

const (
	// MockOff uses the real device only. Open fails if the service cannot be
	// reached. The default.
	MockOff MockPolicy = iota

	// MockAuto tries the real device first and falls back to synthetic frames
	// when the connection fails, no device is attached, or an attached device
	// produces no frames. It switches back the moment real frames arrive, so a
	// device plugged in mid-run takes over on its own.
	MockAuto

	// MockAlways uses synthetic frames only. LeapC is never called, so this
	// works with no Ultraleap software installed and no device attached.
	MockAlways
)

func (p MockPolicy) String() string {
	switch p {
	case MockOff:
		return "off"
	case MockAuto:
		return "auto"
	case MockAlways:
		return "always"
	}
	return "unknown"
}

// MockEnv is the environment variable [Open] consults when no [WithMock]
// option is given.
const MockEnv = "LEAPGO_MOCK"

// ParseMockPolicy interprets the value of [MockEnv].
//
// It accepts "off", "disabled", and "0" for [MockOff]; "auto" and "whennodevice"
// for [MockAuto]; "always", "on", and "1" for [MockAlways]. Matching ignores
// case and surrounding space. The second result is false for anything else,
// including the empty string.
func ParseMockPolicy(raw string) (MockPolicy, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "disabled", "0":
		return MockOff, true
	case "auto", "whennodevice":
		return MockAuto, true
	case "always", "on", "1":
		return MockAlways, true
	}
	return MockOff, false
}

// mockFromEnv resolves the policy from the environment, falling back to MockOff
// when the variable is unset or unrecognised. Split out from Open so the
// precedence is directly testable.
func mockFromEnv(lookup func(string) (string, bool)) MockPolicy {
	raw, ok := lookup(MockEnv)
	if !ok {
		return MockOff
	}
	policy, ok := ParseMockPolicy(raw)
	if !ok {
		return MockOff
	}
	return policy
}

func defaultMockPolicy() MockPolicy { return mockFromEnv(os.LookupEnv) }

// The rules for switching between the real device and the mock, kept as pure
// functions so the branching is testable without a connection.

// startsMockImmediately reports whether the mock should run instead of ever
// touching LeapC.
func startsMockImmediately(p MockPolicy) bool { return p == MockAlways }

// fallsBackOnOpenFailure reports whether a failure to create or open the
// connection should start the mock rather than return an error.
func fallsBackOnOpenFailure(p MockPolicy) bool { return p == MockAuto }

// fallsBackOnError reports whether err, reported while the connection was
// running, means no usable device and so the mock should take over.
func fallsBackOnError(p MockPolicy, err error) bool {
	if p != MockAuto {
		return false
	}
	return isNoDevice(err)
}

func isNoDevice(err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, leapgo.ErrNoDevice):
		return true
	case errors.Is(err, leapgo.ErrNotConnected):
		return true
	}
	return false
}
