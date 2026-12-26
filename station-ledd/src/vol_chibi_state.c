#include <math.h>
#include <stdlib.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_text.h"
#include "ledd_util.h"

static VolChibiState g_vol_chibi = { 0 };

int vol_chibi_is_busy(void) {
    return g_vol_chibi.inited && g_vol_chibi.phase == VOL_ACT_FLOP;
}

static void vol_chibi_reset(int level, float target_ang, int vol_dir,
                            uint32_t ev_seq, uint64_t t_ms) {
    g_vol_chibi.inited = 1;
    g_vol_chibi.last_ms = t_ms;
    g_vol_chibi.last_ev_ms = t_ms;
    g_vol_chibi.last_seq = ev_seq;
    g_vol_chibi.x = 1.5f;
    g_vol_chibi.phase = VOL_ACT_RUN;
    g_vol_chibi.phase_start_ms = t_ms;
    g_vol_chibi.flop_cooldown_until_ms = 0;
    g_vol_chibi.walk_phase = 0.0f;
    g_vol_chibi.spin_energy = 0.0f;
    g_vol_chibi.knob_angle_disp = target_ang;
    g_vol_chibi.last_dir = (vol_dir < 0) ? -1 : 1;
    g_vol_chibi.last_level = level;
}

static float vol_chibi_update(int level, float target_ang, uint64_t t_ms,
                              int vol_dir, uint32_t ev_seq, int ev_delta) {
    if (!g_vol_chibi.inited || t_ms < g_vol_chibi.last_ms ||
        (t_ms - g_vol_chibi.last_ms) > 550ULL) {
        vol_chibi_reset(level, target_ang, vol_dir, ev_seq, t_ms);
    }

    float dt = (float)(t_ms - g_vol_chibi.last_ms) / 1000.0f;
    if (dt < 0.0f) dt = 0.0f;
    if (dt > 0.1f) dt = 0.1f;
    g_vol_chibi.last_ms = t_ms;

    float diff = target_ang - g_vol_chibi.knob_angle_disp;
    g_vol_chibi.knob_angle_disp += diff * clampf(dt * 18.0f, 0.0f, 1.0f);

    if (ev_seq != g_vol_chibi.last_seq) {
        uint64_t dt_ev = (t_ms >= g_vol_chibi.last_ev_ms) ? (t_ms - g_vol_chibi.last_ev_ms) : 9999ULL;
        int mag = abs(ev_delta);
        if (mag < 1) mag = 1;
        float add = (mag == 1) ? 1.0f : fminf(3.2f, (float)mag * 0.85f);
        if (dt_ev < 230ULL) add += 0.95f;
        g_vol_chibi.spin_energy += add;
        g_vol_chibi.last_seq = ev_seq;
        g_vol_chibi.last_ev_ms = t_ms;
        g_vol_chibi.last_dir = (ev_delta < 0 || vol_dir < 0) ? -1 : 1;
        if (g_vol_chibi.phase == VOL_ACT_IDLE) {
            g_vol_chibi.phase = VOL_ACT_TURN;
            g_vol_chibi.phase_start_ms = t_ms;
        }
    }
    g_vol_chibi.last_level = level;
    g_vol_chibi.spin_energy *= expf(-dt * 2.0f);

    if (g_vol_chibi.phase == VOL_ACT_TURN &&
        g_vol_chibi.spin_energy >= 3.6f &&
        t_ms >= g_vol_chibi.flop_cooldown_until_ms) {
        g_vol_chibi.phase = VOL_ACT_FLOP;
        g_vol_chibi.phase_start_ms = t_ms;
        g_vol_chibi.spin_energy = 0.0f;
        g_vol_chibi.x = 7.0f;
    }
    return dt;
}

static void draw_vol_phase_run(MatrixFrame frame, float dt, uint64_t t_ms) {
    g_vol_chibi.x += dt * 18.0f;
    g_vol_chibi.walk_phase += dt * 13.0f;
    if (g_vol_chibi.x >= 7.0f) {
        g_vol_chibi.x = 7.0f;
        g_vol_chibi.phase = VOL_ACT_TURN;
        g_vol_chibi.phase_start_ms = t_ms;
    }
    int cx = (int)lroundf(clampf(g_vol_chibi.x, 1.0f, 7.0f));
    int step = ((int)floorf(g_vol_chibi.walk_phase)) & 3;
    int top_y = (step == 1 || step == 3) ? 0 : 1;
    for (int sx = cx - 2; sx <= cx + 2; sx++) put_px(frame, sx, 13, 26);
    draw_chibi_walk(frame, cx, top_y, 0, EYE_OPEN, 2, (step & 1), step);
    if (cx >= 5) {
        put_px(frame, cx - 5, 12, (step & 1) ? 95 : 50);
        if (cx >= 6 && (step & 1)) put_px(frame, cx - 6, 11, 55);
    }
}

static void draw_vol_phase_idle(MatrixFrame frame, int level, int blink, uint64_t t_ms) {
    int top_y = (level >= 19) ? (((t_ms / 180ULL) & 1ULL) ? 0 : 1) : 1;
    ChibiEye eye = (level == 0) ? EYE_BLINK
                 : (blink ? EYE_BLINK : (level >= 14 ? EYE_HAPPY : EYE_OPEN));
    int mouth = (level >= 14) ? 3 : 2;
    draw_chibi_turn_knob(frame, 7, top_y, 9, eye, mouth, 0, (level >= 19), t_ms);
    if (level == 0) {
        int zy = ((t_ms / 380ULL) & 1ULL) ? 1 : 0;
        put_px(frame, 11, zy, 125);
        put_px(frame, 12, zy, 125);
        put_px(frame, 11, zy + 1, 95);
        put_px(frame, 11, zy + 2, 125);
        put_px(frame, 12, zy + 2, 125);
    } else if (level >= 19) {
        draw_emote_sparkle(frame, 11, 2, (int)(t_ms / 180ULL), 0.95f);
    }
}

void render_volume_matrix(MatrixFrame frame, int level, uint64_t t_ms,
                          uint64_t bounce_ms, int vol_dir, uint32_t ev_seq, int ev_delta) {
    int bounce_dy = (bounce_ms > 0 && t_ms >= bounce_ms && (t_ms - bounce_ms) < 180ULL) ? -1 : 0;
    float target_ang = 135.0f + ((float)level / (float)VOL_STEPS) * 270.0f;
    float dt = vol_chibi_update(level, target_ang, t_ms, vol_dir, ev_seq, ev_delta);

    int fast_spin = (g_vol_chibi.spin_energy > 2.2f) && (g_vol_chibi.phase == VOL_ACT_TURN);
    draw_vol_knob_and_hud(frame, level, g_vol_chibi.knob_angle_disp, bounce_dy, fast_spin, t_ms);

    uint64_t pel = t_ms - g_vol_chibi.phase_start_ms;
    int blink = ((t_ms % 2600ULL) < 130ULL);

    if (g_vol_chibi.phase == VOL_ACT_RUN) {
        draw_vol_phase_run(frame, dt, t_ms);
    } else if (g_vol_chibi.phase == VOL_ACT_TURN) {
        int hand_y = ((int)((t_ms / 110ULL) & 1ULL)) ? 8 : 9;
        int top_y = (bounce_dy < 0) ? 0 : 1;
        ChibiEye eye = fast_spin ? EYE_WIDE
                     : (level >= 15 ? EYE_HAPPY : (blink ? EYE_BLINK : EYE_OPEN));
        int mouth = fast_spin ? 3 : 2;
        draw_chibi_turn_knob(frame, 7, top_y, hand_y, eye, mouth, fast_spin,
                             fast_spin || (bounce_dy < 0), t_ms);
        if ((t_ms - g_vol_chibi.last_ev_ms) > 550ULL) {
            g_vol_chibi.phase = VOL_ACT_IDLE;
            g_vol_chibi.phase_start_ms = t_ms;
        }
    } else if (g_vol_chibi.phase == VOL_ACT_FLOP) {
        if (pel < 220ULL) {
            draw_chibi_slip(frame, 7, t_ms);
        } else if (pel < 1200ULL) {
            draw_chibi_flop(frame, t_ms, pel - 220ULL);
        } else if (pel < 1450ULL) {
            int hy = (pel < 1330ULL) ? 0 : 1;
            draw_chibi_turn_knob(frame, 7, hy, -1, EYE_HAPPY, 2, 0, 1, t_ms);
            put_px(frame, 10, 4, 85);
        } else {
            g_vol_chibi.phase = VOL_ACT_IDLE;
            g_vol_chibi.phase_start_ms = t_ms;
            g_vol_chibi.spin_energy = 0.0f;
            g_vol_chibi.flop_cooldown_until_ms = t_ms + 900ULL;
            draw_chibi_turn_knob(frame, 7, 1, -1, EYE_HAPPY, 2, 0, 0, t_ms);
        }
    } else {
        draw_vol_phase_idle(frame, level, blink, t_ms);
    }
}
