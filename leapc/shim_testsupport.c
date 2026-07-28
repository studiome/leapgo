// Test support: builds a LEAP_HAND whose every field holds a distinct, known
// value and runs it through exactly the copy path a polled frame takes.
//
// This is how the field mapping gets verified without a hand over the device.
// The failure it catches is the quiet one: two fields of the same type
// swapped -- stabilized for velocity, next_joint for prev_joint, ring for
// pinky -- which no amount of staring at plausible-looking tracking data would
// reveal, and which a device with nobody in front of it cannot exercise at all.

#include "shim.h"

#include <string.h>

// The value stamped into one float, derived from a per-field tag so that the Go
// side can predict every number independently of this file's field order.
static float tagged(int tag, int component) { return (float)(tag * 10 + component); }

static void fill_vec(LEAP_VECTOR *v, int tag) {
  v->x = tagged(tag, 1);
  v->y = tagged(tag, 2);
  v->z = tagged(tag, 3);
}

static void fill_quat(LEAP_QUATERNION *q, int tag) {
  q->x = tagged(tag, 1);
  q->y = tagged(tag, 2);
  q->z = tagged(tag, 3);
  q->w = tagged(tag, 4);
}

static void fill_bone(LEAP_BONE *b, int tag) {
  fill_vec(&b->prev_joint, tag + 1);
  fill_vec(&b->next_joint, tag + 2);
  fill_quat(&b->rotation, tag + 3);
  b->width = tagged(tag + 4, 0);
}

// Bone tags are spaced so that no two bones, and no two fields within a bone,
// can collide: digit d bone b gets base tag LEAPGO_BONE_TAG(d, b).
#define LEAPGO_BONE_TAG(digit, bone) (1000 + (digit)*100 + (bone)*10)

void leapgo_synthesise_hand(leapgo_hand *out) {
  LEAP_HAND hand;
  memset(&hand, 0, sizeof(hand));

  hand.id = 4242;
  hand.flags = eLeapHandFlag_GesturePinch;
  hand.type = eLeapHandType_Left;
  hand.confidence = 0.5f;
  hand.visible_time = 1234567;
  hand.pinch_distance = 11.0f;
  hand.grab_angle = 12.0f;
  hand.pinch_strength = 0.25f;
  hand.grab_strength = 0.75f;

  fill_vec(&hand.palm.position, 1);
  fill_vec(&hand.palm.stabilized_position, 2);
  fill_vec(&hand.palm.velocity, 3);
  fill_vec(&hand.palm.normal, 4);
  fill_vec(&hand.palm.direction, 5);
  fill_quat(&hand.palm.orientation, 6);
  hand.palm.width = 77.0f;

  for (int d = 0; d < 5; d++) {
    hand.digits[d].finger_id = d;
    hand.digits[d].is_extended = (d % 2 == 0) ? 1 : 0;
    for (int b = 0; b < 4; b++) {
      fill_bone(&hand.digits[d].bones[b], LEAPGO_BONE_TAG(d, b));
    }
  }
  fill_bone(&hand.arm, LEAPGO_BONE_TAG(9, 0));

  leapgo_copy_hand(out, &hand);
}
