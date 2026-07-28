package leapgo

import (
	"encoding/json"
	"fmt"
	"time"
)

// The wire format here is the one LeapSwift writes, so a recording produced by
// either binding loads in the other: vectors and quaternions are bare arrays,
// and the two duration fields are whole microseconds. Go's own time.Duration
// would serialise as nanoseconds, which is why Hand and Frame override those
// two fields rather than letting the struct tags carry them.

// MarshalJSON encodes the vector as [x, y, z].
func (v Vec3) MarshalJSON() ([]byte, error) {
	return json.Marshal([3]float32{v.X, v.Y, v.Z})
}

// UnmarshalJSON decodes a vector from [x, y, z].
func (v *Vec3) UnmarshalJSON(b []byte) error {
	var a [3]float32
	if err := json.Unmarshal(b, &a); err != nil {
		return fmt.Errorf("leapgo: %s is not a vector: %w", b, err)
	}
	v.X, v.Y, v.Z = a[0], a[1], a[2]
	return nil
}

// MarshalJSON encodes the rotation as [x, y, z, w].
func (q Quat) MarshalJSON() ([]byte, error) {
	return json.Marshal([4]float32{q.X, q.Y, q.Z, q.W})
}

// UnmarshalJSON decodes a rotation from [x, y, z, w].
func (q *Quat) UnmarshalJSON(b []byte) error {
	var a [4]float32
	if err := json.Unmarshal(b, &a); err != nil {
		return fmt.Errorf("leapgo: %s is not a quaternion: %w", b, err)
	}
	q.X, q.Y, q.Z, q.W = a[0], a[1], a[2], a[3]
	return nil
}

// The outer VisibleTime and Timestamp fields below shadow the promoted ones,
// because encoding/json resolves a JSON name collision in favour of the
// shallower field. That keeps every other field described once, in the struct
// definition, instead of duplicated in a parallel wire type.

type handWire struct {
	handAlias
	VisibleTime int64 `json:"visibleTime"`
}

type handAlias Hand

// MarshalJSON writes VisibleTime as whole microseconds.
func (h Hand) MarshalJSON() ([]byte, error) {
	return json.Marshal(handWire{handAlias(h), h.VisibleTime.Microseconds()})
}

// UnmarshalJSON reads VisibleTime as whole microseconds.
func (h *Hand) UnmarshalJSON(b []byte) error {
	var w handWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*h = Hand(w.handAlias)
	h.VisibleTime = time.Duration(w.VisibleTime) * time.Microsecond
	return nil
}

type frameWire struct {
	frameAlias
	Timestamp int64 `json:"timestamp"`
}

type frameAlias Frame

// MarshalJSON writes Timestamp as whole microseconds.
func (f Frame) MarshalJSON() ([]byte, error) {
	// A nil Hands slice would encode as null; frames with no hands should
	// still round-trip as an empty array, the way LeapSwift writes them.
	if f.Hands == nil {
		f.Hands = []Hand{}
	}
	return json.Marshal(frameWire{frameAlias(f), f.Timestamp.Microseconds()})
}

// UnmarshalJSON reads Timestamp as whole microseconds.
func (f *Frame) UnmarshalJSON(b []byte) error {
	var w frameWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*f = Frame(w.frameAlias)
	f.Timestamp = time.Duration(w.Timestamp) * time.Microsecond
	return nil
}
