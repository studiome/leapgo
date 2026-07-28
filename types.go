package leapgo

import (
	"encoding/json"
	"fmt"
	"time"
)

// HandType reports which hand was tracked.
type HandType uint8

// The two hands.
const (
	Left HandType = iota
	Right
)

func (h HandType) String() string {
	switch h {
	case Left:
		return "left"
	case Right:
		return "right"
	}
	return fmt.Sprintf("HandType(%d)", uint8(h))
}

// MarshalJSON encodes the hand as "left" or "right".
func (h HandType) MarshalJSON() ([]byte, error) {
	if h != Left && h != Right {
		return nil, fmt.Errorf("leapgo: cannot marshal %s", h)
	}
	return json.Marshal(h.String())
}

// UnmarshalJSON accepts "left"/"right", and also the {"left":{}} form written
// by LeapSwift, so recordings made by either binding load here.
func (h *HandType) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err != nil {
		var wrapped map[string]json.RawMessage
		if json.Unmarshal(b, &wrapped) != nil || len(wrapped) != 1 {
			return fmt.Errorf("leapgo: %s is not a hand type", b)
		}
		for k := range wrapped {
			name = k
		}
	}
	switch name {
	case "left":
		*h = Left
	case "right":
		*h = Right
	default:
		return fmt.Errorf("leapgo: %q is not a hand type", name)
	}
	return nil
}

// TrackingMode tells the service where the device is mounted and which way it
// faces, which is what orients the tracking origin.
type TrackingMode uint8

// The mounting positions the service recognises.
const (
	// ModeUnknown is reported when the service names a mode this package does
	// not know about. Setting it is not meaningful.
	ModeUnknown TrackingMode = iota
	// ModeDesktop is the device flat on a surface, facing up. The default.
	ModeDesktop
	// ModeHeadMounted is the device on a head-worn display, facing outward.
	ModeHeadMounted
	// ModeScreenTop is the device above a screen, facing down toward the user.
	ModeScreenTop
)

func (m TrackingMode) String() string {
	switch m {
	case ModeDesktop:
		return "desktop"
	case ModeHeadMounted:
		return "head-mounted"
	case ModeScreenTop:
		return "screen-top"
	case ModeUnknown:
		return "unknown"
	}
	return fmt.Sprintf("TrackingMode(%d)", uint8(m))
}

// Bone is one segment of a finger or the forearm.
type Bone struct {
	// PrevJoint is the end nearer the wrist.
	PrevJoint Vec3 `json:"previousJoint"`
	// NextJoint is the end nearer the fingertip.
	NextJoint Vec3 `json:"nextJoint"`
	// Width is the average width of flesh around the bone, in millimetres.
	Width float32 `json:"width"`
	// Rotation is the bone's orientation in world space.
	Rotation Quat `json:"rotation"`
}

// Center returns the midpoint of the bone.
func (b Bone) Center() Vec3 { return b.PrevJoint.Add(b.NextJoint).Scale(0.5) }

// Length returns the bone's length in millimetres.
func (b Bone) Length() float32 { return b.PrevJoint.Distance(b.NextJoint) }

// Finger is a tracked digit and its four bones.
type Finger struct {
	ID int32 `json:"id"`
	// Metacarpal is zero-length for the thumb in the Ultraleap model.
	Metacarpal   Bone `json:"metacarpal"`
	Proximal     Bone `json:"proximal"`
	Intermediate Bone `json:"intermediate"`
	Distal       Bone `json:"distal"`
	// Extended reports whether the finger is roughly straight.
	Extended bool `json:"isExtended"`
}

// Bones returns the four bones in order, knuckle to tip.
func (f Finger) Bones() [4]Bone {
	return [4]Bone{f.Metacarpal, f.Proximal, f.Intermediate, f.Distal}
}

// Tip returns the position of the fingertip.
func (f Finger) Tip() Vec3 { return f.Distal.NextJoint }

// Palm describes the centre of the hand.
type Palm struct {
	// Position is the palm centre, in millimetres from the tracking origin.
	Position Vec3 `json:"position"`
	// Stabilized is a time-filtered Position, steadier for pointing at 2D UI.
	Stabilized Vec3 `json:"stabilizedPosition"`
	// Velocity is the rate of change of Position, in mm/s.
	Velocity Vec3 `json:"velocity"`
	// Normal points out of the palm surface.
	Normal Vec3 `json:"normal"`
	// Direction points from the palm toward the fingers.
	Direction Vec3 `json:"direction"`
	// Orientation is the palm's rotation.
	Orientation Quat `json:"orientation"`
	// Width is the estimated palm width in millimetres with the hand flat.
	Width float32 `json:"width"`
}

// Hand is one fully tracked hand.
type Hand struct {
	// ID is stable for as long as the hand stays tracked.
	ID   uint32   `json:"id"`
	Type HandType `json:"type"`
	// Confidence is the tracking confidence, currently always 1.
	Confidence float32 `json:"confidence"`
	// VisibleTime is how long this hand has been tracked.
	VisibleTime time.Duration `json:"visibleTime"`
	// PinchDistance is the thumb-to-index-tip distance in millimetres.
	PinchDistance float32 `json:"pinchDistance"`
	// GrabAngle is the average angle of the fingers to the palm, in radians.
	GrabAngle float32 `json:"grabAngle"`
	// PinchStrength runs 0 (open) to 1 (fully pinched).
	PinchStrength float32 `json:"pinchStrength"`
	// GrabStrength runs 0 (open) to 1 (closed fist).
	GrabStrength float32 `json:"grabStrength"`
	Palm         Palm    `json:"palm"`
	Thumb        Finger  `json:"thumb"`
	Index        Finger  `json:"index"`
	Middle       Finger  `json:"middle"`
	Ring         Finger  `json:"ring"`
	Pinky        Finger  `json:"pinky"`
	// Arm is the forearm, elbow to wrist.
	Arm Bone `json:"arm"`
	// Pinching reports a detected pinch gesture. Requires a gesture-detection
	// licence from Ultraleap; without one it stays false however the hand is
	// posed, so prefer PinchStrength unless you have that licence.
	Pinching bool `json:"isPinching"`
}

// Fingers returns the five digits in order, thumb to pinky.
func (h Hand) Fingers() [5]Finger {
	return [5]Finger{h.Thumb, h.Index, h.Middle, h.Ring, h.Pinky}
}

// Frame is every hand tracked at one instant.
type Frame struct {
	ID int64 `json:"frameId"`
	// Timestamp is measured on the same clock the service stamps frames with,
	// so differences between frames are meaningful but the zero point is not
	// wall-clock time.
	Timestamp time.Duration `json:"timestamp"`
	// Hands holds zero, one, or two hands.
	Hands []Hand `json:"hands"`
	// Rate is the current tracking frame rate in hertz.
	Rate float32 `json:"frameRate"`
}

// Left returns the left hand, if this frame has one.
func (f Frame) Left() (Hand, bool) { return f.hand(Left) }

// Right returns the right hand, if this frame has one.
func (f Frame) Right() (Hand, bool) { return f.hand(Right) }

func (f Frame) hand(t HandType) (Hand, bool) {
	for _, h := range f.Hands {
		if h.Type == t {
			return h, true
		}
	}
	return Hand{}, false
}

// DeviceInfo describes an attached Ultraleap device.
type DeviceInfo struct {
	// Serial is the device's unique hardware serial number.
	Serial string `json:"serial"`
	// HorizontalFOV is the horizontal field of view in radians.
	//
	// Not every device reports this. A Leap Motion Controller 2 returns 0 here,
	// for VerticalFOV, and for Range, while still reporting Serial and
	// Baseline. That mirrors what LeapC returns.
	HorizontalFOV float32 `json:"horizontalFOV"`
	// VerticalFOV is the vertical field of view in radians. May be 0; see
	// HorizontalFOV.
	VerticalFOV float32 `json:"verticalFOV"`
	// Range is the maximum reliable tracking distance in micrometres. May be 0;
	// see HorizontalFOV.
	Range uint32 `json:"range"`
	// Baseline is the distance between the stereo cameras, in micrometres.
	Baseline uint32 `json:"baseline"`
}

// Status describes a tracker's connection to its source of frames.
type Status struct {
	// Connected reports whether the tracking service is reachable.
	Connected bool `json:"connected"`
	// Device is the open device, or nil when none is open.
	Device *DeviceInfo `json:"device,omitempty"`
	// Mocked reports whether the frames now being delivered are synthetic.
	Mocked bool `json:"mocked"`
}

func (s Status) String() string {
	state := "disconnected"
	if s.Connected {
		state = "connected"
	}
	if s.Mocked {
		state += " (mock)"
	}
	if s.Device != nil {
		state += ", device " + s.Device.Serial
	}
	return state
}

// Tracker is a source of hand-tracking frames.
//
// Both [github.com/studiome/leapgo/leapc.Conn] and
// [github.com/studiome/leapgo/mock.Server] implement it, so code that consumes
// tracking data can be written once and run against either.
//
// The three channels are all closed when the tracker stops, so ranging over
// Frames terminates on Close or on cancellation of the context the tracker was
// started with.
type Tracker interface {
	// Frames returns the channel tracking frames arrive on.
	//
	// The channel is buffered and lossy: a consumer slower than the frame rate
	// causes frames to be dropped rather than stalling the tracker. Dropped
	// counts them.
	Frames() <-chan Frame

	// Errors returns the channel recoverable failures arrive on.
	//
	// These are failures with nowhere to be returned, because they happened
	// while the tracker was processing an event rather than inside a call you
	// made. The tracker keeps running after reporting one.
	Errors() <-chan error

	// Status returns the channel connection and device changes arrive on. The
	// current status is sent on every change.
	Status() <-chan Status

	// Dropped returns the number of frames discarded because Frames was full.
	Dropped() uint64

	// Close stops the tracker and closes its channels. It is safe to call more
	// than once.
	Close() error
}
