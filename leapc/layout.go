package leapc

/*
#include "shim.h"
*/
import "C"

import "unsafe"

// StructSize records how large one struct is on each side of the cgo boundary.
type StructSize struct {
	Name string
	// InC is what the C compiler computes, which is what LeapC was built with.
	InC uintptr
	// InGo is what cgo generated for the Go side.
	InGo uintptr
}

// Agrees reports whether both languages lay the struct out at the same size.
func (s StructSize) Agrees() bool { return s.InC == s.InGo }

// The sizes are gathered here rather than in the test because cgo cannot be
// used from a _test.go file: no test can name C.leapgo_hand or C.sizeof_LEAP_HAND
// directly, so the measurement has to happen in an ordinary file.

// ShimSizes measures the structs the shim hands to Go. These are plain,
// union-free, naturally aligned structs, so both languages must agree on every
// one of them — TestShimLayoutMatches fails if they ever do not, because that
// would silently corrupt every frame read through them.
func ShimSizes() []StructSize {
	var (
		vec    C.leapgo_vec
		quat   C.leapgo_quat
		bone   C.leapgo_bone
		digit  C.leapgo_digit
		palm   C.leapgo_palm
		hand   C.leapgo_hand
		frame  C.leapgo_frame
		device C.leapgo_device
	)
	return []StructSize{
		{"leapgo_vec", C.sizeof_leapgo_vec, unsafe.Sizeof(vec)},
		{"leapgo_quat", C.sizeof_leapgo_quat, unsafe.Sizeof(quat)},
		{"leapgo_bone", C.sizeof_leapgo_bone, unsafe.Sizeof(bone)},
		{"leapgo_digit", C.sizeof_leapgo_digit, unsafe.Sizeof(digit)},
		{"leapgo_palm", C.sizeof_leapgo_palm, unsafe.Sizeof(palm)},
		{"leapgo_hand", C.sizeof_leapgo_hand, unsafe.Sizeof(hand)},
		{"leapgo_frame", C.sizeof_leapgo_frame, unsafe.Sizeof(frame)},
		{"leapgo_device", C.sizeof_leapgo_device, unsafe.Sizeof(device)},
	}
}

// LeapCSizes measures LeapC's own structs, which are #pragma pack(1) and so do
// not all survive the trip. They are the reason the shim exists; nothing in
// this package reads them from Go.
func LeapCSizes() []StructSize {
	var (
		config C.LEAP_CONNECTION_CONFIG
		msg    C.LEAP_CONNECTION_MESSAGE
		hand   C.LEAP_HAND
		digit  C.LEAP_DIGIT
		bone   C.LEAP_BONE
		palm   C.LEAP_PALM
		vec    C.LEAP_VECTOR
		quat   C.LEAP_QUATERNION
		track  C.LEAP_TRACKING_EVENT
		info   C.LEAP_DEVICE_INFO
		ref    C.LEAP_DEVICE_REF
		ver    C.LEAP_VERSION
	)
	return []StructSize{
		{"LEAP_CONNECTION_CONFIG", C.sizeof_LEAP_CONNECTION_CONFIG, unsafe.Sizeof(config)},
		{"LEAP_CONNECTION_MESSAGE", C.sizeof_LEAP_CONNECTION_MESSAGE, unsafe.Sizeof(msg)},
		{"LEAP_HAND", C.sizeof_LEAP_HAND, unsafe.Sizeof(hand)},
		{"LEAP_DIGIT", C.sizeof_LEAP_DIGIT, unsafe.Sizeof(digit)},
		{"LEAP_BONE", C.sizeof_LEAP_BONE, unsafe.Sizeof(bone)},
		{"LEAP_PALM", C.sizeof_LEAP_PALM, unsafe.Sizeof(palm)},
		{"LEAP_VECTOR", C.sizeof_LEAP_VECTOR, unsafe.Sizeof(vec)},
		{"LEAP_QUATERNION", C.sizeof_LEAP_QUATERNION, unsafe.Sizeof(quat)},
		{"LEAP_TRACKING_EVENT", C.sizeof_LEAP_TRACKING_EVENT, unsafe.Sizeof(track)},
		{"LEAP_DEVICE_INFO", C.sizeof_LEAP_DEVICE_INFO, unsafe.Sizeof(info)},
		{"LEAP_DEVICE_REF", C.sizeof_LEAP_DEVICE_REF, unsafe.Sizeof(ref)},
		{"LEAP_VERSION", C.sizeof_LEAP_VERSION, unsafe.Sizeof(ver)},
	}
}
