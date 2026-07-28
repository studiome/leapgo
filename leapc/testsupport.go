package leapc

/*
#include "shim.h"
*/
import "C"

import "github.com/studiome/leapgo"

// SyntheticHand builds a hand whose every field carries a distinct known value,
// pushed through the same C-to-Go path a polled frame takes, and returns the
// converted result.
//
// It exists for TestHandFieldMapping. That test cannot live in a _test.go file
// on its own, because cgo is not permitted there, so the C call has to be
// wrapped here.
//
// The value in each float is BoneFieldValue or PalmFieldValue of the field's
// tag, which lets the test predict every number from the field's identity
// rather than from this package's field order — so swapping two same-typed
// fields anywhere along the path is caught.
func SyntheticHand() leapgo.Hand {
	var hand C.leapgo_hand
	C.leapgo_synthesise_hand(&hand)
	return convertHand(&hand)
}

// Tag numbering, mirroring shim_testsupport.c.
const (
	// PalmPositionTag and the four that follow tag the palm's vector fields.
	PalmPositionTag    = 1
	PalmStabilizedTag  = 2
	PalmVelocityTag    = 3
	PalmNormalTag      = 4
	PalmDirectionTag   = 5
	PalmOrientationTag = 6

	// SyntheticPalmWidth, and the scalars below it, are stamped directly.
	SyntheticPalmWidth    = 77
	SyntheticHandID       = 4242
	SyntheticConfidence   = 0.5
	SyntheticPinchDist    = 11
	SyntheticGrabAngle    = 12
	SyntheticPinchStrong  = 0.25
	SyntheticGrabStrong   = 0.75
	SyntheticVisibleMicro = 1234567
)

// BoneTag is the base tag of digit d's bone b, matching LEAPGO_BONE_TAG. The
// forearm uses digit 9, bone 0.
func BoneTag(digit, bone int) int { return 1000 + digit*100 + bone*10 }

// FieldValue is the number stamped into component c of the field tagged tag.
// Components are 1, 2, 3 for x, y, z and 4 for a quaternion's w.
func FieldValue(tag, component int) float32 { return float32(tag*10 + component) }

// Within a bone, prev_joint, next_joint, rotation, and width take the base tag
// plus 1, 2, 3, and 4 respectively.
const (
	BonePrevOffset = 1
	BoneNextOffset = 2
	BoneRotOffset  = 3
	BoneWidthOff   = 4
)
