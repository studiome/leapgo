package leapc

/*
#cgo darwin CFLAGS: -I"/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/include"
#cgo darwin LDFLAGS: -L"/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/lib" -lLeapC.6 -Wl,-rpath,"/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/lib"

// On Linux the tracking service package installs LeapC.h into /usr/include,
// which the compiler already searches, so only the library needs locating. The
// soname is spelled out rather than passed as -lLeapC so that the link fails on
// a Gemini v5 install, which ships libLeapC.so.5, instead of building against a
// version this package does not support.
#cgo linux LDFLAGS: -L/usr/lib/ultraleap-hand-tracking-service -l:libLeapC.so.6 -Wl,-rpath,/usr/lib/ultraleap-hand-tracking-service

#include "shim.h"
*/
import "C"

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/studiome/leapgo"
	"github.com/studiome/leapgo/mock"
)

// How long each LeapPollConnection waits for an event. It also bounds how long
// Close takes: the poll loop can only notice cancellation between calls.
const pollTimeout = 100 * time.Millisecond

// Conn is a connection to the Ultraleap tracking service.
//
// It implements [leapgo.Tracker]. Create one with [Open], read frames from
// [leapgo.Stream.Frames], and call [Conn.Close] when done.
type Conn struct {
	*leapgo.Stream

	conn     C.LEAP_CONNECTION
	hasConn  bool
	policy   MockPolicy
	scenario mock.Scenario
	mode     leapgo.TrackingMode

	cancel context.CancelFunc
	// Closed by the poll goroutine on its way out. Nil when no poll loop runs,
	// which is the case under MockAlways.
	polled    chan struct{}
	closeOnce sync.Once

	// Guards the device handle and every LeapC call that is not the poll
	// itself. LeapPollConnection is the one call that must not overlap itself,
	// and only the poll goroutine makes it.
	mu        sync.Mutex
	device    C.LEAP_DEVICE
	hasDevice bool
	deviceID  *leapgo.DeviceInfo
	connected bool

	// Guards the fallback mock and its relay goroutine.
	mockMu    sync.Mutex
	mockSrv   *mock.Server
	mockRelay chan struct{}

	// Set by the first real tracking frame, so the fallback timer does not
	// preempt a device that is merely slow to start.
	sawRealFrame atomic.Bool
}

// Open connects to the tracking service and starts delivering frames.
//
// Streaming stops, and the channels close, when ctx is cancelled or
// [Conn.Close] is called.
//
// A successful Open means the connection was opened locally, not that the
// service answered. Wait for a [leapgo.Status] with Connected set before
// concluding that tracking is actually working; see the package documentation
// on the App Sandbox for a case where nothing ever arrives and no error is
// reported.
func Open(ctx context.Context, opts ...Option) (*Conn, error) {
	cfg := config{
		policy:   defaultMockPolicy(),
		scenario: mock.IdleRightHand,
		mode:     leapgo.ModeDesktop,
		fallback: 2 * time.Second,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	ctx, cancel := context.WithCancel(ctx)
	c := &Conn{
		Stream:   leapgo.NewStream(cfg.buffer),
		policy:   cfg.policy,
		scenario: cfg.scenario,
		mode:     cfg.mode,
		cancel:   cancel,
	}

	// Cancelling ctx has to close the channels, not just stop the sources
	// feeding them, or a range over Frames would block forever after the last
	// frame. Close is idempotent, so this racing an explicit Close is fine.
	go func() {
		<-ctx.Done()
		c.Close()
	}()

	if startsMockImmediately(cfg.policy) {
		c.startMock(ctx)
		return c, nil
	}

	if rs := C.leapgo_create_connection(&c.conn); rs != C.eLeapRS_Success {
		err := leapgo.NewResultError("LeapCreateConnection", uint32(rs))
		if fallsBackOnOpenFailure(cfg.policy) {
			c.startMock(ctx)
			return c, nil
		}
		cancel()
		c.Stream.Close()
		return nil, err
	}
	c.hasConn = true

	if rs := C.LeapOpenConnection(c.conn); rs != C.eLeapRS_Success {
		err := leapgo.NewResultError("LeapOpenConnection", uint32(rs))
		C.LeapDestroyConnection(c.conn)
		c.hasConn = false
		if fallsBackOnOpenFailure(cfg.policy) {
			c.startMock(ctx)
			return c, nil
		}
		cancel()
		c.Stream.Close()
		return nil, err
	}

	c.polled = make(chan struct{})
	go c.poll(ctx)

	if fallsBackOnOpenFailure(cfg.policy) && cfg.fallback > 0 {
		go c.fallbackAfter(ctx, cfg.fallback)
	}
	return c, nil
}

// poll owns the connection handle for as long as it runs. It is the only
// caller of LeapPollConnection, which LeapC rejects if it overlaps itself.
func (c *Conn) poll(ctx context.Context) {
	defer close(c.polled)

	// Reused across iterations: the shim copies into these, so no allocation
	// happens per frame beyond the Go frame that is actually delivered.
	var (
		frame     C.leapgo_frame
		hands     [C.LEAPGO_MAX_HANDS]C.leapgo_hand
		eventType C.uint32_t
		modeSet   bool
	)

	for {
		if ctx.Err() != nil {
			return
		}

		rs := C.leapgo_poll(c.conn, C.uint32_t(pollTimeout.Milliseconds()),
			&eventType, &frame, &hands[0])

		switch rs {
		case C.eLeapRS_Timeout:
			continue

		case C.eLeapRS_Success:
			switch eventType {
			case C.eLeapEventType_Connection:
				c.setConnected(true)
				if !modeSet {
					modeSet = true
					// Best effort: a mode the service rejects is not worth
					// tearing the connection down for.
					c.SendError(c.SetTrackingMode(c.mode))
				}
				c.openDevice(ctx, false)

			case C.eLeapEventType_ConnectionLost:
				c.setConnected(false)
				c.maybeFallBack(ctx, leapgo.ErrNotConnected)

			case C.eLeapEventType_Device:
				c.openDevice(ctx, true)

			case C.eLeapEventType_DeviceLost:
				c.closeDevice()

			case C.eLeapEventType_Tracking:
				c.sawRealFrame.Store(true)
				// A real device is producing frames again, so hand control
				// back from whatever was standing in for it.
				c.stopMock()
				c.SendFrame(convertFrame(&frame, &hands))
			}

		case C.eLeapRS_NotConnected:
			c.setConnected(false)
			c.maybeFallBack(ctx, leapgo.ErrNotConnected)

		default:
			c.SendError(leapgo.NewResultError("LeapPollConnection", uint32(rs)))
		}
	}
}

// convertFrame turns the shim's copy into Go values. Every pointer the service
// owned was already resolved in C, so nothing here can outlive a poll.
func convertFrame(frame *C.leapgo_frame, hands *[C.LEAPGO_MAX_HANDS]C.leapgo_hand) leapgo.Frame {
	n := int(frame.n_copied)
	out := leapgo.Frame{
		ID:        int64(frame.frame_id),
		Timestamp: time.Duration(frame.timestamp) * time.Microsecond,
		Rate:      float32(frame.framerate),
	}
	if n > 0 {
		out.Hands = make([]leapgo.Hand, n)
		for i := range out.Hands {
			out.Hands[i] = convertHand(&hands[i])
		}
	}
	return out
}

func convertHand(h *C.leapgo_hand) leapgo.Hand {
	side := leapgo.Right
	if h._type == C.eLeapHandType_Left {
		side = leapgo.Left
	}
	return leapgo.Hand{
		ID:            uint32(h.id),
		Type:          side,
		Confidence:    float32(h.confidence),
		VisibleTime:   time.Duration(h.visible_time) * time.Microsecond,
		PinchDistance: float32(h.pinch_distance),
		GrabAngle:     float32(h.grab_angle),
		PinchStrength: float32(h.pinch_strength),
		GrabStrength:  float32(h.grab_strength),
		Palm: leapgo.Palm{
			Position:    convertVec(h.palm.position),
			Stabilized:  convertVec(h.palm.stabilized),
			Velocity:    convertVec(h.palm.velocity),
			Normal:      convertVec(h.palm.normal),
			Direction:   convertVec(h.palm.direction),
			Orientation: convertQuat(h.palm.orientation),
			Width:       float32(h.palm.width),
		},
		Thumb:    convertDigit(&h.digits[0]),
		Index:    convertDigit(&h.digits[1]),
		Middle:   convertDigit(&h.digits[2]),
		Ring:     convertDigit(&h.digits[3]),
		Pinky:    convertDigit(&h.digits[4]),
		Arm:      convertBone(&h.arm),
		Pinching: uint32(h.flags)&uint32(C.eLeapHandFlag_GesturePinch) != 0,
	}
}

func convertDigit(d *C.leapgo_digit) leapgo.Finger {
	return leapgo.Finger{
		ID:           int32(d.id),
		Metacarpal:   convertBone(&d.bones[0]),
		Proximal:     convertBone(&d.bones[1]),
		Intermediate: convertBone(&d.bones[2]),
		Distal:       convertBone(&d.bones[3]),
		Extended:     d.extended != 0,
	}
}

func convertBone(b *C.leapgo_bone) leapgo.Bone {
	return leapgo.Bone{
		PrevJoint: convertVec(b.prev_joint),
		NextJoint: convertVec(b.next_joint),
		Width:     float32(b.width),
		Rotation:  convertQuat(b.rotation),
	}
}

func convertVec(v C.leapgo_vec) leapgo.Vec3 {
	return leapgo.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func convertQuat(q C.leapgo_quat) leapgo.Quat {
	return leapgo.Quat{X: float32(q.x), Y: float32(q.y), Z: float32(q.z), W: float32(q.w)}
}

// openDevice opens the first device the service lists, if none is open yet.
//
// It runs on both the connection event and the device event, and needs both.
// The service reports zero devices immediately after connecting and has only
// enumerated them by the time it sends its device event, so opening on the
// connection event alone always misses the device; opening on the device event
// alone would miss one that was already attached before we connected.
//
// reportMissing distinguishes the two: the device event promises a device is
// enumerable, so finding none is a real failure worth reporting, whereas after
// the connection event it is the normal case and the device event that follows
// will retry.
func (c *Conn) openDevice(ctx context.Context, reportMissing bool) {
	c.mu.Lock()
	if c.hasDevice {
		c.mu.Unlock()
		return
	}
	var (
		device C.LEAP_DEVICE
		found  C.uint32_t
	)
	rs := C.leapgo_open_first_device(c.conn, &device, &found)
	switch {
	case rs != C.eLeapRS_Success:
		c.mu.Unlock()
		err := leapgo.NewResultError("LeapOpenDevice", uint32(rs))
		c.SendError(err)
		c.maybeFallBack(ctx, err)
		return
	case found == 0:
		c.mu.Unlock()
		if reportMissing {
			c.SendError(leapgo.ErrNoDevice)
			c.maybeFallBack(ctx, leapgo.ErrNoDevice)
		}
		return
	}

	c.device = device
	c.hasDevice = true
	info, err := c.deviceInfoLocked()
	if err == nil {
		c.deviceID = &info
	}
	c.mu.Unlock()

	c.publishStatus()
}

func (c *Conn) closeDevice() {
	c.mu.Lock()
	if c.hasDevice {
		C.LeapCloseDevice(c.device)
		c.hasDevice = false
		c.deviceID = nil
	}
	c.mu.Unlock()
	c.publishStatus()
}

func (c *Conn) setConnected(connected bool) {
	c.mu.Lock()
	changed := c.connected != connected
	c.connected = connected
	c.mu.Unlock()
	if changed {
		c.publishStatus()
	}
}

func (c *Conn) publishStatus() {
	c.SendStatus(c.CurrentStatus())
}

// CurrentStatus reports the connection state right now, without waiting for the
// next value on the status channel.
func (c *Conn) CurrentStatus() leapgo.Status {
	c.mu.Lock()
	status := leapgo.Status{Connected: c.connected, Device: c.deviceID}
	c.mu.Unlock()

	c.mockMu.Lock()
	if c.mockSrv != nil {
		status.Mocked = true
		if status.Device == nil {
			device := c.mockSrv.Device()
			status.Device = &device
		}
		status.Connected = true
	}
	c.mockMu.Unlock()
	return status
}

// Device returns the open device, or false when none is open.
func (c *Conn) Device() (leapgo.DeviceInfo, bool) {
	c.mockMu.Lock()
	srv := c.mockSrv
	c.mockMu.Unlock()
	if srv != nil {
		return srv.Device(), true
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasDevice {
		return leapgo.DeviceInfo{}, false
	}
	info, err := c.deviceInfoLocked()
	if err != nil {
		return leapgo.DeviceInfo{}, false
	}
	return info, true
}

// deviceInfoLocked requires c.mu and a device to be open.
func (c *Conn) deviceInfoLocked() (leapgo.DeviceInfo, error) {
	var info C.leapgo_device
	if rs := C.leapgo_device_info(c.device, &info); rs != C.eLeapRS_Success {
		return leapgo.DeviceInfo{}, leapgo.NewResultError("LeapGetDeviceInfo", uint32(rs))
	}
	return leapgo.DeviceInfo{
		Serial:        C.GoString(&info.serial[0]),
		HorizontalFOV: float32(info.h_fov),
		VerticalFOV:   float32(info.v_fov),
		Range:         uint32(info._range),
		Baseline:      uint32(info.baseline),
	}, nil
}

// SetTrackingMode tells the service how the device is mounted.
//
// The service applies the change asynchronously, so the first few frames after
// this returns still reflect the old mode. While mocked the mode is recorded
// and otherwise ignored, since synthetic frames do not depend on it.
func (c *Conn) SetTrackingMode(m leapgo.TrackingMode) error {
	c.mockMu.Lock()
	mocked := c.mockSrv != nil
	c.mockMu.Unlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.mode = m
	if mocked {
		return nil
	}
	if !c.hasConn {
		return leapgo.ErrNotConnected
	}
	mode, ok := trackingModeC(m)
	if !ok {
		return leapgo.NewResultError("LeapSetTrackingMode", rsInvalidArgument)
	}
	if rs := C.LeapSetTrackingMode(c.conn, mode); rs != C.eLeapRS_Success {
		return leapgo.NewResultError("LeapSetTrackingMode", uint32(rs))
	}
	return nil
}

const rsInvalidArgument = 0xE2010001

func trackingModeC(m leapgo.TrackingMode) (C.eLeapTrackingMode, bool) {
	switch m {
	case leapgo.ModeDesktop:
		return C.eLeapTrackingMode_Desktop, true
	case leapgo.ModeHeadMounted:
		return C.eLeapTrackingMode_HMD, true
	case leapgo.ModeScreenTop:
		return C.eLeapTrackingMode_ScreenTop, true
	}
	return C.eLeapTrackingMode_Unknown, false
}

// SetBackgroundFrames asks the service to keep delivering frames while the
// program is not frontmost. The user can veto the policy in the Ultraleap
// control panel, so a success here is a request granted, not a guarantee.
//
// While mocked this succeeds and does nothing: synthetic frames have no notion
// of application focus.
func (c *Conn) SetBackgroundFrames(enabled bool) error {
	c.mockMu.Lock()
	mocked := c.mockSrv != nil
	c.mockMu.Unlock()
	if mocked {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasConn {
		return leapgo.ErrNotConnected
	}
	flag := C.int(0)
	if enabled {
		flag = 1
	}
	if rs := C.leapgo_set_background_frames(c.conn, flag); rs != C.eLeapRS_Success {
		return leapgo.NewResultError("LeapSetPolicyFlags", uint32(rs))
	}
	return nil
}

// VersionPart selects which component [Conn.Version] reports on.
type VersionPart uint8

// The components of the tracking stack that carry a version.
const (
	// ClientLibrary is the LeapC library linked into this process.
	ClientLibrary VersionPart = iota
	// ClientProtocol is the protocol version that library speaks.
	ClientProtocol
	// ServerLibrary is the Ultraleap tracking service.
	ServerLibrary
	// ServerProtocol is the protocol version the service speaks.
	ServerProtocol
)

// Version is a major.minor.patch triple.
type Version struct {
	Major, Minor, Patch int32
}

func (v Version) String() string {
	return itoa(v.Major) + "." + itoa(v.Minor) + "." + itoa(v.Patch)
}

func itoa(v int32) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	pos := len(buf)
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

// Version reports the version of one component of the tracking stack.
//
// While mocked it returns a zero version rather than an error, because callers
// generally log or display this rather than branch on it.
func (c *Conn) Version(part VersionPart) (Version, error) {
	c.mockMu.Lock()
	mocked := c.mockSrv != nil
	c.mockMu.Unlock()
	if mocked {
		return Version{}, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasConn {
		return Version{}, leapgo.ErrNotConnected
	}
	var major, minor, patch C.int32_t
	rs := C.leapgo_version(c.conn, C.uint32_t(versionPartC(part)), &major, &minor, &patch)
	if rs != C.eLeapRS_Success {
		return Version{}, leapgo.NewResultError("LeapGetVersion", uint32(rs))
	}
	return Version{Major: int32(major), Minor: int32(minor), Patch: int32(patch)}, nil
}

func versionPartC(p VersionPart) C.eLeapVersionPart {
	switch p {
	case ClientProtocol:
		return C.eLeapVersionPart_ClientProtocol
	case ServerLibrary:
		return C.eLeapVersionPart_ServerLibrary
	case ServerProtocol:
		return C.eLeapVersionPart_ServerProtocol
	}
	return C.eLeapVersionPart_ClientLibrary
}

// Close stops tracking and releases the connection.
//
// It waits for the poll loop to return before destroying the connection, since
// LeapDestroyConnection during a poll would take the handle out from under it.
// That makes Close take up to pollTimeout. Calling it more than once is safe. A
// closed Conn cannot be reopened; call [Open] again.
func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		if c.polled != nil {
			<-c.polled
		}
		c.stopMock()

		c.mu.Lock()
		if c.hasDevice {
			C.LeapCloseDevice(c.device)
			c.hasDevice = false
		}
		if c.hasConn {
			C.LeapCloseConnection(c.conn)
			C.LeapDestroyConnection(c.conn)
			c.hasConn = false
		}
		c.mu.Unlock()

		c.Stream.Close()
	})
	return nil
}

var _ leapgo.Tracker = (*Conn)(nil)
