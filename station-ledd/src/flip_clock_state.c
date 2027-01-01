#include <math.h>
#include "ledd_flip_clock.h"

static FlipClockState g_flip = { 0 };

void flip_clock_reset(FlipClockState *st, int hh, int mm, uint64_t t_ms) {
    st->inited = 1;
    st->last_ms = t_ms;
    st->disp_hh = hh;
    st->disp_mm = mm;
    st->target_hh = hh;
    st->target_mm = mm;
    st->old_hh = hh;
    st->old_mm = mm;
    st->phase = FLIP_SIT;
    st->phase_start_ms = t_ms;
    st->ch_x = 5.0f;
    st->walk_phase = 0.0f;
    st->celebrate = 0;
}

static void enter_phase(FlipClockState *st, FlipPhase p, uint64_t t_ms) {
    st->phase = p;
    st->phase_start_ms = t_ms;
}

void flip_clock_step(FlipClockState *st, int hh, int mm, int ss, uint64_t t_ms) {
    (void)ss;
    if (!st->inited || t_ms < st->last_ms || (t_ms - st->last_ms) > 1200ULL) {
        flip_clock_reset(st, hh, mm, t_ms);
        return;
    }

    float dt = (float)(t_ms - st->last_ms) / 1000.0f;
    if (dt < 0.0f) dt = 0.0f;
    if (dt > 0.1f) dt = 0.1f;
    st->last_ms = t_ms;

    if (hh != st->target_hh || mm != st->target_mm) {
        st->old_hh = st->disp_hh;
        st->old_mm = st->disp_mm;
        st->target_hh = hh;
        st->target_mm = mm;
        st->celebrate = (mm == 0) ? 2 : ((mm == 30) ? 1 : 0);
        if (st->phase == FLIP_SIT || st->phase == FLIP_WALK_BACK) {
            enter_phase(st, FLIP_WALK_TO, t_ms);
        }
    }

    uint64_t el = t_ms - st->phase_start_ms;
    if (st->phase == FLIP_WALK_TO) {
        st->ch_x += 6.5f * dt;
        st->walk_phase += 10.0f * dt;
        if (st->ch_x >= 9.5f) {
            st->ch_x = 9.5f;
            if (st->disp_hh != st->target_hh) enter_phase(st, FLIP_HOUR, t_ms);
            else enter_phase(st, FLIP_MIN, t_ms);
        }
    } else if (st->phase == FLIP_HOUR) {
        if (el >= 700ULL) {
            st->disp_hh = st->target_hh;
            enter_phase(st, FLIP_MIN, t_ms);
        }
    } else if (st->phase == FLIP_MIN) {
        if (el >= 700ULL) {
            st->disp_mm = st->target_mm;
            if (st->celebrate > 0) enter_phase(st, FLIP_CLAP, t_ms);
            else enter_phase(st, FLIP_WALK_BACK, t_ms);
        }
    } else if (st->phase == FLIP_CLAP) {
        float diff = 7.0f - st->ch_x;
        float step = 6.0f * dt;
        if (fabsf(diff) <= step) st->ch_x = 7.0f;
        else st->ch_x += (diff > 0.0f ? step : -step);

        uint64_t dur = (st->celebrate >= 2) ? 3800ULL : 3200ULL;
        if (el >= dur) {
            enter_phase(st, FLIP_WALK_BACK, t_ms);
        }
    } else if (st->phase == FLIP_WALK_BACK) {
        st->ch_x -= 6.5f * dt;
        st->walk_phase += 10.0f * dt;
        if (st->ch_x <= 5.0f) {
            st->ch_x = 5.0f;
            st->celebrate = 0;
            enter_phase(st, FLIP_SIT, t_ms);
        }
    }
}

int flip_clock_is_clapping(void) {
    return g_flip.inited && g_flip.phase == FLIP_CLAP;
}

int flip_clock_is_flipping(void) {
    return g_flip.inited && (g_flip.phase == FLIP_HOUR || g_flip.phase == FLIP_MIN);
}

void render_flip_clock(MatrixFrame frame, int hh, int mm, int ss, uint64_t t_ms) {
    flip_clock_step(&g_flip, hh, mm, ss, t_ms);
    flip_clock_render_scene(frame, &g_flip, ss, t_ms);
}
