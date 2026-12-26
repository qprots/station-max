#ifndef LEDD_FLIP_CLOCK_H
#define LEDD_FLIP_CLOCK_H

#include <stdint.h>
#include "ledd_types.h"

typedef enum {
    FLIP_SIT = 0,
    FLIP_WALK_TO = 1,
    FLIP_HOUR = 2,
    FLIP_MIN = 3,
    FLIP_CLAP = 4,
    FLIP_WALK_BACK = 5
} FlipPhase;

typedef struct {
    int inited;
    uint64_t last_ms;
    int disp_hh;
    int disp_mm;
    int target_hh;
    int target_mm;
    int old_hh;
    int old_mm;
    FlipPhase phase;
    uint64_t phase_start_ms;
    float ch_x;
    float walk_phase;
    int celebrate; /* 0 = none, 1 = half-hour, 2 = new hour */
} FlipClockState;

void flip_clock_reset(FlipClockState *st, int hh, int mm, uint64_t t_ms);
void flip_clock_step(FlipClockState *st, int hh, int mm, int ss, uint64_t t_ms);
void flip_clock_render_scene(MatrixFrame frame, const FlipClockState *st, int ss, uint64_t t_ms);
void render_flip_clock(MatrixFrame frame, int hh, int mm, int ss, uint64_t t_ms);
void render_ring_flip_clock(RingFrame rgb, int ss, uint64_t t_ms);

void draw_flip_chibi_sit(MatrixFrame frame, int cx, int ss, uint64_t t_ms);
void draw_flip_chibi_reach(MatrixFrame frame, int cx, int reach_y, uint64_t t_ms);
void draw_flip_chibi_clap(MatrixFrame frame, int cx, int celebrate_lvl, uint64_t t_ms);

int flip_clock_is_clapping(void);
int flip_clock_is_flipping(void);
void run_flip_preview(void);

#endif /* LEDD_FLIP_CLOCK_H */
