package mock

import (
	"math"
	"time"

	"github.com/studiome/leapgo"
)

// Pose is a synthetic hand placement and finger curl at one instant.
//
// A Pose carries no notion of time. It is the input to [NewHand], which builds
// a full skeleton from it; the time-derived fields, [leapgo.Palm].Velocity and
// [leapgo.Hand].VisibleTime, are filled in by [NewFrame], which does have a
// timeline to differentiate against.
type Pose struct {
	// Position is the palm centre, in millimetres from the tracking origin.
	Position leapgo.Vec3
	// Orientation rotates the whole hand.
	Orientation leapgo.Quat
	// Curl is how far the index, middle, ring, and pinky fingers are curled,
	// in that order: 0 is straight, 1 is fully closed into the palm.
	Curl [4]float32
	// ThumbCurl is the same for the thumb.
	ThumbCurl float32
}

// NewFrame builds the frame of scenario at elapsed, stamped with id.
//
// rate is both the frame rate reported on the result and the step used to
// derive palm velocity, by differencing against the pose one frame earlier.
//
// Every value is a pure function of the arguments — no clock, no randomness, no
// shared state — so the same arguments always produce the same frame. That is
// what lets [Generate] serialise a scenario once and have it stay correct.
func NewFrame(scenario Scenario, id int64, elapsed time.Duration, rate float32) leapgo.Frame {
	if rate <= 0 {
		rate = DefaultFrameRate
	}
	seconds := elapsed.Seconds()
	dt := 1 / float64(rate)

	var hands []leapgo.Hand
	// Left first, matching the order LeapSwift writes, so recordings from
	// either binding compare directly.
	for _, side := range []leapgo.HandType{leapgo.Left, leapgo.Right} {
		current, ok := poseAt(scenario, side, seconds)
		if !ok {
			continue
		}
		velocity := leapgo.Vec3{}
		if previous, ok := poseAt(scenario, side, seconds-dt); ok {
			velocity = current.Position.Sub(previous.Position).Scale(float32(1 / dt))
		}

		hand := NewHand(side, defaultID(side), current)
		hand.Palm.Velocity = velocity
		// Quantised to microseconds, the granularity both the service and the
		// recording format report, so a frame survives a JSON round trip
		// unchanged.
		hand.VisibleTime = time.Duration(math.Max(0, seconds)*1e6) * time.Microsecond
		hands = append(hands, hand)
	}

	return leapgo.Frame{
		ID:        id,
		Timestamp: time.Duration(math.Round(seconds*1e6)) * time.Microsecond,
		Hands:     hands,
		Rate:      rate,
	}
}

// NewHand builds one hand from a pose.
//
// VisibleTime and palm velocity are zero, because neither can be derived from a
// single instantaneous pose. Use [NewFrame] when those need real values.
//
// The left hand is the exact mirror of the right across the X axis.
func NewHand(side leapgo.HandType, id uint32, pose Pose) leapgo.Hand {
	mirror := side == leapgo.Left
	thumb := buildFinger(thumbSpec, pose.ThumbCurl, pose, 0, mirror)
	index := buildFinger(indexSpec, pose.Curl[0], pose, 1, mirror)
	middle := buildFinger(middleSpec, pose.Curl[1], pose, 2, mirror)
	ring := buildFinger(ringSpec, pose.Curl[2], pose, 3, mirror)
	pinky := buildFinger(pinkySpec, pose.Curl[3], pose, 4, mirror)

	pinchDistance := thumb.Tip().Distance(index.Tip())
	grab := (pose.Curl[0] + pose.Curl[1] + pose.Curl[2] + pose.Curl[3]) / 4
	pinch := unitClamp((pinchOpenDistance - pinchDistance) / (pinchOpenDistance - pinchClosedDistance))

	return leapgo.Hand{
		ID:            id,
		Type:          side,
		Confidence:    1,
		PinchDistance: pinchDistance,
		GrabAngle:     grab * maxGrabAngle,
		PinchStrength: pinch,
		GrabStrength:  grab,
		Palm:          buildPalm(pose),
		Thumb:         thumb,
		Index:         index,
		Middle:        middle,
		Ring:          ring,
		Pinky:         pinky,
		Arm:           buildArm(pose),
		Pinching:      pinch > 0.8,
	}
}

// PoseAt returns the pose of side in scenario at elapsed, and whether that hand
// is present in the scenario at all. Presence never varies within a scenario.
func PoseAt(scenario Scenario, side leapgo.HandType, elapsed time.Duration) (Pose, bool) {
	return poseAt(scenario, side, elapsed.Seconds())
}

func poseAt(scenario Scenario, side leapgo.HandType, seconds float64) (Pose, bool) {
	switch scenario {
	case IdleRightHand:
		if side != leapgo.Right {
			return Pose{}, false
		}
		return idlePose(seconds, 0), true
	case BothHandsIdle:
		offset := float32(-90)
		if side == leapgo.Right {
			offset = 90
		}
		return idlePose(seconds, offset), true
	case OpenClose:
		if side != leapgo.Right {
			return Pose{}, false
		}
		c := cycle(seconds, 2)
		return Pose{
			Position:    leapgo.Vec3{X: 0, Y: 200, Z: 40},
			Orientation: leapgo.Identity,
			Curl:        [4]float32{c, c, c, c},
			ThumbCurl:   c * 0.8,
		}, true
	case Pinch:
		if side != leapgo.Right {
			return Pose{}, false
		}
		c := cycle(seconds, 2)
		return Pose{
			Position:    leapgo.Vec3{X: 0, Y: 180, Z: 30},
			Orientation: leapgo.Identity,
			Curl:        [4]float32{c, 0.15, 0.15, 0.15},
			ThumbCurl:   c,
		}, true
	case Wave:
		if side != leapgo.Right {
			return Pose{}, false
		}
		t := float32(seconds)
		return Pose{
			Position:    leapgo.Vec3{X: sin(t*2*math.Pi) * 80, Y: 200, Z: 30},
			Orientation: leapgo.Identity,
			Curl:        [4]float32{0.1, 0.1, 0.1, 0.1},
			ThumbCurl:   0.1,
		}, true
	}
	// NoHands, and anything unrecognised.
	return Pose{}, false
}

// A relaxed hand, swaying gently on two slow out-of-phase sinusoids so the
// motion never repeats over a short loop.
func idlePose(seconds float64, lateralOffset float32) Pose {
	t := float32(seconds)
	return Pose{
		Position: leapgo.Vec3{
			X: lateralOffset + sin(t*0.6)*4,
			Y: 180 + cos(t*0.4)*3,
			Z: 30,
		},
		Orientation: leapgo.Identity,
		Curl:        [4]float32{0.1, 0.1, 0.1, 0.1},
		ThumbCurl:   0.15,
	}
}

// cycle rises from 0 to 1 and back over period seconds.
func cycle(seconds, period float64) float32 {
	return (sin(2*math.Pi*float32(seconds/period)) + 1) / 2
}

// fingerSpec is one finger's local-space geometry and curl range, plus where it
// attaches to the palm. Every spec describes the right hand; buildFinger
// reflects it for the left.
type fingerSpec struct {
	// root is where the metacarpal starts, relative to the palm centre.
	root leapgo.Vec3
	// direction is the finger's unit direction before any curl.
	direction leapgo.Vec3
	// lengths are the bone lengths: metacarpal, proximal, intermediate, distal.
	lengths [4]float32
	// widths are the bone widths, in the same order.
	widths [4]float32
	// jointMax is the flexion angle reached at curl == 1 at each of the three
	// curling joints: MCP (knuckle), PIP, and DIP.
	jointMax [3]float32
	// flexAxis is the axis all three curling joints rotate about.
	flexAxis leapgo.Vec3
	// oppositionAxis and oppositionMax describe an extra rotation applied once
	// before flexion, scaled directly by curl rather than per joint. Zero for
	// the four fingers. For the thumb it swings the whole chain across the palm
	// toward the index finger as it curls, which is what lets the pinch
	// scenario actually bring the fingertips together: flexion alone can only
	// close the gap in two of three axes, since rotating about a fixed axis
	// never moves a point along that axis.
	oppositionAxis leapgo.Vec3
	oppositionMax  float32
}

var (
	// referenceForward is the local-hand axis from palm centre to fingertips.
	referenceForward = leapgo.Vec3{X: 0, Y: 1, Z: 0}
	// lateralAxis is what the four fingers, and the thumb's flexion, curl about.
	lateralAxis = leapgo.Vec3{X: 1, Y: 0, Z: 0}
)

// buildFinger builds one bone chain and transforms it into world space.
//
// Bones curl by rotating the local direction about flexAxis, cumulatively at
// each joint: the metacarpal is unrotated, the proximal picks up the MCP angle,
// the intermediate adds PIP, the distal adds DIP. The thumb also takes a
// one-time opposition rotation first.
//
// For the left hand, mirror reflects each computed point and direction across
// X = 0 as it goes, rather than mirroring the rotation math that produced them.
// Reflecting a rotation's axis without also negating its angle changes its
// handedness, not just its placement, and the result is hard to spot by eye.
// Mirroring the output sidesteps that: if P(i+1) = P(i) + d(i), then reflecting
// both sides gives M(P(i+1)) = M(P(i)) + M(d(i)), so reflecting the root once
// and each step's direction as it is produced yields exactly the mirror image
// at every joint, by induction, regardless of how d(i) was computed.
func buildFinger(spec fingerSpec, curl float32, pose Pose, id int32, mirror bool) leapgo.Finger {
	mcp := spec.jointMax[0] * curl
	pip := spec.jointMax[1] * curl
	dip := spec.jointMax[2] * curl
	cumulative := [4]float32{0, mcp, mcp + pip, mcp + pip + dip}

	opposition := leapgo.AxisAngle(spec.oppositionMax*curl, spec.oppositionAxis)
	base := opposition.Mul(leapgo.RotationBetween(referenceForward, spec.direction))

	sign := float32(1)
	if mirror {
		sign = -1
	}

	prev := leapgo.Vec3{X: spec.root.X * sign, Y: spec.root.Y, Z: spec.root.Z}
	var bones [4]leapgo.Bone
	for i := range bones {
		flex := leapgo.AxisAngle(-cumulative[i], spec.flexAxis)
		rotated := flex.Mul(base).Act(referenceForward)
		local := leapgo.Vec3{X: rotated.X * sign, Y: rotated.Y, Z: rotated.Z}
		next := prev.Add(local.Scale(spec.lengths[i]))

		bones[i] = leapgo.Bone{
			PrevJoint: worldPoint(prev, pose),
			NextJoint: worldPoint(next, pose),
			Width:     spec.widths[i],
			Rotation:  pose.Orientation.Mul(leapgo.RotationBetween(referenceForward, local)),
		}
		prev = next
	}

	return leapgo.Finger{
		ID:           id,
		Metacarpal:   bones[0],
		Proximal:     bones[1],
		Intermediate: bones[2],
		Distal:       bones[3],
		Extended:     curl < 0.4,
	}
}

func buildPalm(pose Pose) leapgo.Palm {
	position := worldPoint(leapgo.Vec3{}, pose)
	return leapgo.Palm{
		Position:    position,
		Stabilized:  position,
		Normal:      pose.Orientation.Act(leapgo.Vec3{X: 0, Y: 0, Z: -1}),
		Direction:   pose.Orientation.Act(referenceForward),
		Orientation: pose.Orientation,
		Width:       palmWidth,
	}
}

// buildArm returns the forearm, from the elbow to the wrist.
func buildArm(pose Pose) leapgo.Bone {
	wrist := leapgo.Vec3{X: 0, Y: -20, Z: 0}
	elbow := wrist.Add(leapgo.Vec3{X: 0, Y: -1, Z: 0}.Scale(armLength))
	return leapgo.Bone{
		PrevJoint: worldPoint(elbow, pose),
		NextJoint: worldPoint(wrist, pose),
		Width:     armWidth,
		Rotation:  pose.Orientation,
	}
}

func worldPoint(local leapgo.Vec3, pose Pose) leapgo.Vec3 {
	return pose.Orientation.Act(local).Add(pose.Position)
}

func defaultID(side leapgo.HandType) uint32 {
	if side == leapgo.Right {
		return 1
	}
	return 2
}

func unitClamp(v float32) float32 {
	return min(max(v, 0), 1)
}

// sin and cos take and return float32 so the phase arithmetic matches the
// single-precision maths the poses are described in.
func sin(x float32) float32 { return float32(math.Sin(float64(x))) }
func cos(x float32) float32 { return float32(math.Cos(float64(x))) }

func deg(d float32) float32 { return d * math.Pi / 180 }

// Hand proportions, in millimetres and radians.
const (
	palmWidth           = 85
	armWidth            = 40
	armLength           = 250
	pinchOpenDistance   = 60
	pinchClosedDistance = 20
	maxGrabAngle        = 2.6
)

var (
	thumbSpec = fingerSpec{
		root:           leapgo.Vec3{X: 28, Y: -12, Z: 10},
		direction:      leapgo.Vec3{X: 0.55, Y: 0.65, Z: 0.45}.Unit(),
		lengths:        [4]float32{0, 40, 32, 24},
		widths:         [4]float32{18, 18, 15, 12},
		jointMax:       [3]float32{deg(50), deg(60), deg(50)},
		flexAxis:       lateralAxis,
		oppositionAxis: leapgo.Vec3{X: 0, Y: 0, Z: 1},
		oppositionMax:  deg(40),
	}
	indexSpec = fingerSpec{
		root:           leapgo.Vec3{X: 30, Y: 12, Z: 0},
		direction:      leapgo.Vec3{X: 0.15, Y: 1, Z: 0}.Unit(),
		lengths:        [4]float32{68, 39, 22, 16},
		widths:         [4]float32{20, 17, 14, 11},
		jointMax:       [3]float32{deg(90), deg(100), deg(70)},
		flexAxis:       lateralAxis,
		oppositionAxis: lateralAxis,
	}
	middleSpec = fingerSpec{
		root:           leapgo.Vec3{X: 9, Y: 17, Z: 0},
		direction:      leapgo.Vec3{X: 0, Y: 1, Z: 0},
		lengths:        [4]float32{65, 45, 26, 18},
		widths:         [4]float32{21, 18, 15, 12},
		jointMax:       [3]float32{deg(95), deg(105), deg(75)},
		flexAxis:       lateralAxis,
		oppositionAxis: lateralAxis,
	}
	ringSpec = fingerSpec{
		root:           leapgo.Vec3{X: -10, Y: 15, Z: 0},
		direction:      leapgo.Vec3{X: -0.12, Y: 1, Z: 0}.Unit(),
		lengths:        [4]float32{58, 41, 25, 17},
		widths:         [4]float32{19, 16, 13, 10},
		jointMax:       [3]float32{deg(90), deg(100), deg(70)},
		flexAxis:       lateralAxis,
		oppositionAxis: lateralAxis,
	}
	pinkySpec = fingerSpec{
		root:           leapgo.Vec3{X: -27, Y: 10, Z: 0},
		direction:      leapgo.Vec3{X: -0.28, Y: 1, Z: 0}.Unit(),
		lengths:        [4]float32{53, 32, 18, 15},
		widths:         [4]float32{16, 13, 11, 9},
		jointMax:       [3]float32{deg(85), deg(95), deg(65)},
		flexAxis:       lateralAxis,
		oppositionAxis: lateralAxis,
	}
)
