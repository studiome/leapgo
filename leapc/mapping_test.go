package leapc

import (
	"testing"
	"time"

	"github.com/studiome/leapgo"
)

// TestHandFieldMapping checks every field of the LEAP_HAND to leapgo.Hand path,
// using a hand built in C with a distinct value in each field.
//
// This is the test a device cannot substitute for. Real tracking data is
// plausible in every field at once, so a mapping that reads stabilized where it
// meant velocity, or ring where it meant pinky, produces output that looks
// entirely reasonable. Distinct per-field values make any such swap a hard
// failure — and unlike the live tests, this one runs with nothing attached.
func TestHandFieldMapping(t *testing.T) {
	hand := SyntheticHand()

	if hand.ID != SyntheticHandID {
		t.Errorf("ID = %d, want %d", hand.ID, SyntheticHandID)
	}
	if hand.Type != leapgo.Left {
		t.Errorf("Type = %v, want left", hand.Type)
	}
	if !hand.Pinching {
		t.Error("Pinching = false; the pinch gesture flag was set")
	}
	if hand.VisibleTime != SyntheticVisibleMicro*time.Microsecond {
		t.Errorf("VisibleTime = %v, want %v", hand.VisibleTime, SyntheticVisibleMicro*time.Microsecond)
	}

	scalars := []struct {
		name string
		got  float32
		want float32
	}{
		{"Confidence", hand.Confidence, SyntheticConfidence},
		{"PinchDistance", hand.PinchDistance, SyntheticPinchDist},
		{"GrabAngle", hand.GrabAngle, SyntheticGrabAngle},
		{"PinchStrength", hand.PinchStrength, SyntheticPinchStrong},
		{"GrabStrength", hand.GrabStrength, SyntheticGrabStrong},
		{"Palm.Width", hand.Palm.Width, SyntheticPalmWidth},
	}
	for _, s := range scalars {
		if s.got != s.want {
			t.Errorf("%s = %v, want %v", s.name, s.got, s.want)
		}
	}

	palmVectors := []struct {
		name string
		got  leapgo.Vec3
		tag  int
	}{
		{"Palm.Position", hand.Palm.Position, PalmPositionTag},
		{"Palm.Stabilized", hand.Palm.Stabilized, PalmStabilizedTag},
		{"Palm.Velocity", hand.Palm.Velocity, PalmVelocityTag},
		{"Palm.Normal", hand.Palm.Normal, PalmNormalTag},
		{"Palm.Direction", hand.Palm.Direction, PalmDirectionTag},
	}
	for _, v := range palmVectors {
		wantVec(t, v.name, v.got, v.tag)
	}
	wantQuat(t, "Palm.Orientation", hand.Palm.Orientation, PalmOrientationTag)

	// Finger order is the part most easily transposed, since all five have
	// identical shape and nothing but position in the struct distinguishes them.
	fingerNames := [5]string{"Thumb", "Index", "Middle", "Ring", "Pinky"}
	boneNames := [4]string{"Metacarpal", "Proximal", "Intermediate", "Distal"}
	for d, finger := range hand.Fingers() {
		if finger.ID != int32(d) {
			t.Errorf("%s.ID = %d, want %d", fingerNames[d], finger.ID, d)
		}
		wantExtended := d%2 == 0
		if finger.Extended != wantExtended {
			t.Errorf("%s.Extended = %v, want %v", fingerNames[d], finger.Extended, wantExtended)
		}
		for b, bone := range finger.Bones() {
			wantBone(t, fingerNames[d]+"."+boneNames[b], bone, BoneTag(d, b))
		}
	}

	wantBone(t, "Arm", hand.Arm, BoneTag(9, 0))
}

func wantBone(t *testing.T, name string, bone leapgo.Bone, tag int) {
	t.Helper()
	wantVec(t, name+".PrevJoint", bone.PrevJoint, tag+BonePrevOffset)
	wantVec(t, name+".NextJoint", bone.NextJoint, tag+BoneNextOffset)
	wantQuat(t, name+".Rotation", bone.Rotation, tag+BoneRotOffset)
	if want := FieldValue(tag+BoneWidthOff, 0); bone.Width != want {
		t.Errorf("%s.Width = %v, want %v", name, bone.Width, want)
	}
}

func wantVec(t *testing.T, name string, got leapgo.Vec3, tag int) {
	t.Helper()
	want := leapgo.Vec3{
		X: FieldValue(tag, 1),
		Y: FieldValue(tag, 2),
		Z: FieldValue(tag, 3),
	}
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func wantQuat(t *testing.T, name string, got leapgo.Quat, tag int) {
	t.Helper()
	want := leapgo.Quat{
		X: FieldValue(tag, 1),
		Y: FieldValue(tag, 2),
		Z: FieldValue(tag, 3),
		W: FieldValue(tag, 4),
	}
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}
