// Plain-C accessors over LeapC, so that Go never reads a LeapC struct directly.
//
// LeapC.h is `#pragma pack(1)` from top to bottom, and cgo lays Go structs out
// with natural alignment. It cannot always reconcile the two, and where it
// fails it fails silently -- these differ, by the same amounts on both
// macOS/arm64 and Linux/amd64:
//
//     LEAP_HAND               C=1084  Go=1088
//     LEAP_DEVICE_REF         C=12    Go=16
//     LEAP_DEVICE_INFO        C=44    Go=48
//     LEAP_CONNECTION_CONFIG  C=20    Go=24
//
// Reading LEAP_HAND from Go would take every field after the padding point from
// the wrong offset, and passing a Go slice of LEAP_DEVICE_REF to
// LeapGetDeviceList would stride 16 bytes over a list LeapC wrote at 12, so
// every entry past the first is garbage.
//
// Everything below therefore does its struct handling in C and hands Go copies
// in the naturally aligned, union-free structs declared here, which both sides
// lay out identically. TestShimLayoutMatches checks that they still do.
//
// The unions are the second reason a shim is needed: LEAP_VECTOR,
// LEAP_QUATERNION, LEAP_DIGIT, LEAP_HAND, and LEAP_CONNECTION_MESSAGE all
// contain anonymous unions, which cgo renders as opaque byte arrays -- not even
// `v.x` is reachable from Go.

#ifndef LEAPGO_SHIM_H
#define LEAPGO_SHIM_H

#include <LeapC.h>
#include <stdint.h>

// How many hands leapgo_poll will copy out of one frame. LeapC tracks two;
// the margin costs nothing and keeps a future third from overflowing.
#define LEAPGO_MAX_HANDS 4

// The serial buffer size. Ultraleap serials are around 16 characters.
#define LEAPGO_SERIAL_MAX 128

typedef struct {
  float x, y, z;
} leapgo_vec;

typedef struct {
  float x, y, z, w;
} leapgo_quat;

typedef struct {
  leapgo_vec prev_joint;
  leapgo_vec next_joint;
  leapgo_quat rotation;
  float width;
} leapgo_bone;

typedef struct {
  leapgo_bone bones[4]; // metacarpal, proximal, intermediate, distal
  int32_t id;
  uint32_t extended;
} leapgo_digit;

typedef struct {
  leapgo_vec position;
  leapgo_vec stabilized;
  leapgo_vec velocity;
  leapgo_vec normal;
  leapgo_vec direction;
  leapgo_quat orientation;
  float width;
} leapgo_palm;

typedef struct {
  uint64_t visible_time;
  uint32_t id;
  uint32_t flags;
  int32_t type; // eLeapHandType: 0 left, 1 right
  float confidence;
  float pinch_distance;
  float grab_angle;
  float pinch_strength;
  float grab_strength;
  leapgo_palm palm;
  leapgo_digit digits[5]; // thumb, index, middle, ring, pinky
  leapgo_bone arm;
} leapgo_hand;

typedef struct {
  int64_t frame_id;
  int64_t timestamp; // microseconds, on LeapGetNow's clock
  float framerate;
  uint32_t n_hands;  // hands in the frame, which may exceed n_copied
  uint32_t n_copied; // hands actually written to the caller's buffer
} leapgo_frame;

typedef struct {
  char serial[LEAPGO_SERIAL_MAX];
  float h_fov;
  float v_fov;
  uint32_t range;
  uint32_t baseline;
} leapgo_device;

// Creates a connection with the tracking origin at the device centre. The
// config struct is sized here, in C, because sizeof disagrees across the
// language boundary.
uint32_t leapgo_create_connection(LEAP_CONNECTION *out);

// Polls once, and copies a tracking event's payload out before returning.
//
// Doing both in one call is what makes the copy safe: every pointer inside a
// LEAP_CONNECTION_MESSAGE is owned by the connection and is invalidated by the
// next LeapPollConnection, so there is no window in which Go could hold one.
//
// Returns the eLeapRS from LeapPollConnection. On success *type receives the
// eLeapEventType. For a tracking event, *frame and up to LEAPGO_MAX_HANDS
// entries of hands[] are filled in; for anything else they are left alone.
uint32_t leapgo_poll(LEAP_CONNECTION conn, uint32_t timeout_ms, uint32_t *type,
                     leapgo_frame *frame, leapgo_hand *hands);

// Opens the first device on the connection. *found receives how many devices
// the service listed, so a caller can tell "none attached" (Success, found 0)
// from a failure to open one that is.
uint32_t leapgo_open_first_device(LEAP_CONNECTION conn, LEAP_DEVICE *out,
                                  uint32_t *found);

// Reads device information, including the serial, which LeapC returns through a
// two-call length-then-buffer protocol.
uint32_t leapgo_device_info(LEAP_DEVICE dev, leapgo_device *out);

// Requests, or clears, the background-frames policy.
uint32_t leapgo_set_background_frames(LEAP_CONNECTION conn, int enabled);

// Reads one component's version. LEAP_VERSION happens to lay out identically on
// both sides today, but it goes through the shim like everything else so that
// the rule "no LeapC struct crosses into Go" has no exceptions to remember.
uint32_t leapgo_version(LEAP_CONNECTION conn, uint32_t part, int32_t *major,
                        int32_t *minor, int32_t *patch);

// Copies one LEAP_HAND into the flat form Go reads. Exposed rather than kept
// internal to shim.c so that shim_testsupport.c can drive the same path.
void leapgo_copy_hand(leapgo_hand *dst, const LEAP_HAND *src);

// Test support, defined in shim_testsupport.c: fills out with a hand whose
// every field holds a distinct known value, copied through leapgo_copy_hand.
// See TestHandFieldMapping.
void leapgo_synthesise_hand(leapgo_hand *out);

#endif // LEAPGO_SHIM_H
