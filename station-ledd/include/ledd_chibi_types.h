#ifndef LEDD_CHIBI_TYPES_H
#define LEDD_CHIBI_TYPES_H

#include <stdint.h>

typedef enum {
    CHIBI_POSE_FRONT = 0,
    CHIBI_POSE_WALK = 1,
    CHIBI_POSE_BACK = 2
} ChibiPose;

typedef enum {
    EYE_OPEN = 0,
    EYE_BLINK = 1,
    EYE_HAPPY = 2,
    EYE_WINK = 3,
    EYE_WIDE = 4
} ChibiEye;

typedef enum {
    ACT_IDLE = 0,
    ACT_WALK = 1,
    ACT_WAVE = 2,
    ACT_HEART = 3,
    ACT_DANCE = 4,
    ACT_TWIRL = 5,
    ACT_WINK = 6,
    ACT_THINK = 7
} ChibiAct;

typedef enum {
    VOL_ACT_RUN = 0,
    VOL_ACT_TURN = 1,
    VOL_ACT_FLOP = 2,
    VOL_ACT_IDLE = 3
} VolChibiAct;

typedef struct {
    int cx;
    int dy;
    ChibiPose pose;
    int flip;
    ChibiAct action;
    ChibiEye eye;
    int gaze_y;
    int mouth;
    int blush;
    int tail_lift;
    int walk_step;
    int dance_beat;
    int wave_frame;
    uint64_t t_ms;
    float prog;
} ChibiPoseParams;

typedef struct {
    int inited;
    uint64_t last_ms;
    int prev_ch_state;
    float x;
    float target_x;
    int facing; /* 0 = right, 1 = left */
    ChibiAct action;
    uint64_t action_start_ms;
    uint64_t action_dur_ms;
    float walk_phase;
    uint32_t rng;
    int last_emote;
} ChibiState;

typedef struct {
    int inited;
    uint64_t last_ms;
    uint64_t last_ev_ms;
    uint32_t last_seq;
    float x;
    VolChibiAct phase;
    uint64_t phase_start_ms;
    uint64_t flop_cooldown_until_ms;
    float walk_phase;
    float spin_energy;
    float knob_angle_disp;
    int last_dir;
    int last_level;
} VolChibiState;

#endif /* LEDD_CHIBI_TYPES_H */
