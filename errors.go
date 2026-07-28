package leapgo

import (
	"errors"
	"fmt"
)

// Sentinel errors reported by trackers. Test for them with [errors.Is]; a
// [ResultError] carrying the equivalent LeapC result code matches too, so
//
//	errors.Is(err, leapgo.ErrNotConnected)
//
// is true both for the sentinel itself and for a raw eLeapRS_NotConnected from
// the C library.
var (
	// ErrNotConnected means the tracking service is not reachable. Most often
	// it simply is not running.
	ErrNotConnected = errors.New("leapgo: not connected to the tracking service")

	// ErrNoDevice means the service is reachable but no device is attached.
	ErrNoDevice = errors.New("leapgo: no device found")

	// ErrClosed means the tracker has already been closed.
	ErrClosed = errors.New("leapgo: tracker is closed")

	// ErrUnsupported means the service rejected the request as unsupported,
	// typically a licensed feature that this installation does not have.
	ErrUnsupported = errors.New("leapgo: operation not supported")
)

// ResultError wraps a non-success eLeapRS result code from LeapC.
//
// Op names the LeapC call that returned it, so an error reads as
// "leapgo: LeapOpenDevice: device cannot be opened (0xe7010005)".
type ResultError struct {
	// Op is the LeapC function that failed.
	Op string
	// Code is the raw eLeapRS value.
	Code uint32
}

func (e *ResultError) Error() string {
	return fmt.Sprintf("leapgo: %s: %s (%#x)", e.Op, resultText(e.Code), e.Code)
}

// Is maps the result codes that have a sentinel onto it, so callers can test
// for a condition without knowing which LeapC call produced it.
func (e *ResultError) Is(target error) bool {
	switch target {
	case ErrNotConnected:
		return e.Code == rsNotConnected || e.Code == rsHandshakeIncomplete || e.Code == rsUnexpectedClosed
	case ErrNoDevice:
		return e.Code == rsCannotOpenDevice || e.Code == rsNotAvailable
	case ErrUnsupported:
		return e.Code == rsUnsupported
	}
	return false
}

// The eLeapRS values leapgo reasons about by name. The rest are rendered
// numerically by resultText.
const (
	rsUnknownError         = 0xE2010000
	rsInvalidArgument      = 0xE2010001
	rsInsufficientResource = 0xE2010002
	rsInsufficientBuffer   = 0xE2010003
	rsTimeout              = 0xE2010004
	rsNotConnected         = 0xE2010005
	rsHandshakeIncomplete  = 0xE2010006
	rsBufferSizeOverflow   = 0xE2010007
	rsProtocolError        = 0xE2010008
	rsInvalidClientID      = 0xE2010009
	rsUnexpectedClosed     = 0xE201000A
	rsConcurrentPoll       = 0xE201000F
	rsNotAvailable         = 0xE7010002
	rsNotStreaming         = 0xE7010004
	rsCannotOpenDevice     = 0xE7010005
	rsUnsupported          = 0xE7010006
)

var resultNames = map[uint32]string{
	rsUnknownError:         "unknown error",
	rsInvalidArgument:      "invalid argument",
	rsInsufficientResource: "insufficient resources",
	rsInsufficientBuffer:   "insufficient buffer",
	rsTimeout:              "timed out",
	rsNotConnected:         "not connected",
	rsHandshakeIncomplete:  "handshake incomplete",
	rsBufferSizeOverflow:   "buffer size overflow",
	rsProtocolError:        "protocol error",
	rsInvalidClientID:      "invalid client id",
	rsUnexpectedClosed:     "connection closed unexpectedly",
	rsConcurrentPoll:       "concurrent poll",
	rsNotAvailable:         "not available",
	rsNotStreaming:         "not streaming",
	rsCannotOpenDevice:     "device cannot be opened",
	rsUnsupported:          "unsupported",
}

func resultText(code uint32) string {
	if name, ok := resultNames[code]; ok {
		return name
	}
	return "unrecognised result code"
}

// NewResultError builds a [ResultError]. Bindings call it; it is exported so a
// mock or a test can construct the same errors a real device produces.
func NewResultError(op string, code uint32) *ResultError {
	return &ResultError{Op: op, Code: code}
}
