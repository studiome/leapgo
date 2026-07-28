#include "shim.h"

#include <stdlib.h>
#include <string.h>

static void copy_vec(leapgo_vec *dst, const LEAP_VECTOR *src) {
  dst->x = src->x;
  dst->y = src->y;
  dst->z = src->z;
}

static void copy_quat(leapgo_quat *dst, const LEAP_QUATERNION *src) {
  dst->x = src->x;
  dst->y = src->y;
  dst->z = src->z;
  dst->w = src->w;
}

static void copy_bone(leapgo_bone *dst, const LEAP_BONE *src) {
  copy_vec(&dst->prev_joint, &src->prev_joint);
  copy_vec(&dst->next_joint, &src->next_joint);
  copy_quat(&dst->rotation, &src->rotation);
  dst->width = src->width;
}

static void copy_digit(leapgo_digit *dst, const LEAP_DIGIT *src) {
  for (int i = 0; i < 4; i++) {
    copy_bone(&dst->bones[i], &src->bones[i]);
  }
  dst->id = src->finger_id;
  dst->extended = src->is_extended;
}

static void copy_palm(leapgo_palm *dst, const LEAP_PALM *src) {
  copy_vec(&dst->position, &src->position);
  copy_vec(&dst->stabilized, &src->stabilized_position);
  copy_vec(&dst->velocity, &src->velocity);
  copy_vec(&dst->normal, &src->normal);
  copy_vec(&dst->direction, &src->direction);
  copy_quat(&dst->orientation, &src->orientation);
  dst->width = src->width;
}

void leapgo_copy_hand(leapgo_hand *dst, const LEAP_HAND *src) {
  dst->visible_time = src->visible_time;
  dst->id = src->id;
  dst->flags = src->flags;
  dst->type = (int32_t)src->type;
  dst->confidence = src->confidence;
  dst->pinch_distance = src->pinch_distance;
  dst->grab_angle = src->grab_angle;
  dst->pinch_strength = src->pinch_strength;
  dst->grab_strength = src->grab_strength;
  copy_palm(&dst->palm, &src->palm);
  for (int i = 0; i < 5; i++) {
    copy_digit(&dst->digits[i], &src->digits[i]);
  }
  copy_bone(&dst->arm, &src->arm);
}

uint32_t leapgo_create_connection(LEAP_CONNECTION *out) {
  LEAP_CONNECTION_CONFIG config;
  memset(&config, 0, sizeof(config));
  config.size = sizeof(config);
  config.flags = 0;
  config.server_namespace = NULL;
  config.tracking_origin = eLeapTrackingOrigin_DeviceCenter;
  return (uint32_t)LeapCreateConnection(&config, out);
}

uint32_t leapgo_poll(LEAP_CONNECTION conn, uint32_t timeout_ms, uint32_t *type,
                     leapgo_frame *frame, leapgo_hand *hands) {
  LEAP_CONNECTION_MESSAGE msg;
  memset(&msg, 0, sizeof(msg));
  msg.size = sizeof(msg);

  eLeapRS rs = LeapPollConnection(conn, timeout_ms, &msg);
  if (rs != eLeapRS_Success) {
    return (uint32_t)rs;
  }
  *type = (uint32_t)msg.type;
  if (msg.type != eLeapEventType_Tracking || msg.tracking_event == NULL) {
    return (uint32_t)rs;
  }

  const LEAP_TRACKING_EVENT *ev = msg.tracking_event;
  frame->frame_id = ev->info.frame_id;
  frame->timestamp = ev->info.timestamp;
  frame->framerate = ev->framerate;
  frame->n_hands = ev->nHands;

  uint32_t n = ev->nHands;
  if (n > LEAPGO_MAX_HANDS) {
    n = LEAPGO_MAX_HANDS;
  }
  if (ev->pHands == NULL) {
    n = 0;
  }
  for (uint32_t i = 0; i < n; i++) {
    leapgo_copy_hand(&hands[i], &ev->pHands[i]);
  }
  frame->n_copied = n;
  return (uint32_t)rs;
}

uint32_t leapgo_open_first_device(LEAP_CONNECTION conn, LEAP_DEVICE *out,
                                  uint32_t *found) {
  uint32_t count = 0;
  *found = 0;

  eLeapRS rs = LeapGetDeviceList(conn, NULL, &count);
  if (rs != eLeapRS_Success) {
    return (uint32_t)rs;
  }
  *found = count;
  if (count == 0) {
    return (uint32_t)eLeapRS_Success;
  }

  LEAP_DEVICE_REF *refs = (LEAP_DEVICE_REF *)calloc(count, sizeof(*refs));
  if (refs == NULL) {
    return (uint32_t)eLeapRS_InsufficientResources;
  }
  rs = LeapGetDeviceList(conn, refs, &count);
  if (rs == eLeapRS_Success) {
    *found = count;
    if (count > 0) {
      rs = LeapOpenDevice(refs[0], out);
    }
  }
  free(refs);
  return (uint32_t)rs;
}

uint32_t leapgo_device_info(LEAP_DEVICE dev, leapgo_device *out) {
  LEAP_DEVICE_INFO info;
  memset(&info, 0, sizeof(info));
  info.size = sizeof(info);
  info.serial = NULL;

  // First call reports the serial length it needs and nothing else useful.
  eLeapRS rs = LeapGetDeviceInfo(dev, &info);
  if (rs != eLeapRS_Success) {
    return (uint32_t)rs;
  }

  uint32_t len = info.serial_length;
  char *buf = (char *)calloc(len > 0 ? len : 1, 1);
  if (buf == NULL) {
    return (uint32_t)eLeapRS_InsufficientResources;
  }
  info.serial = buf;
  rs = LeapGetDeviceInfo(dev, &info);
  if (rs == eLeapRS_Success) {
    memset(out, 0, sizeof(*out));
    if (len > 0) {
      uint32_t n = len < LEAPGO_SERIAL_MAX ? len : LEAPGO_SERIAL_MAX - 1;
      memcpy(out->serial, buf, n);
      out->serial[n] = '\0';
    }
    out->h_fov = info.h_fov;
    out->v_fov = info.v_fov;
    out->range = info.range;
    out->baseline = info.baseline;
  }
  free(buf);
  return (uint32_t)rs;
}

uint32_t leapgo_version(LEAP_CONNECTION conn, uint32_t part, int32_t *major,
                        int32_t *minor, int32_t *patch) {
  LEAP_VERSION version;
  memset(&version, 0, sizeof(version));
  eLeapRS rs = LeapGetVersion(conn, (eLeapVersionPart)part, &version);
  if (rs == eLeapRS_Success) {
    *major = version.major;
    *minor = version.minor;
    *patch = version.patch;
  }
  return (uint32_t)rs;
}

uint32_t leapgo_set_background_frames(LEAP_CONNECTION conn, int enabled) {
  const uint64_t flag = (uint64_t)eLeapPolicyFlag_BackgroundFrames;
  uint64_t set = enabled ? flag : 0;
  uint64_t clear = enabled ? 0 : flag;
  return (uint32_t)LeapSetPolicyFlags(conn, set, clear);
}
