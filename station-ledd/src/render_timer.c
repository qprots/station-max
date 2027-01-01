#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_config.h"
#include "ledd_json.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_text.h"
#include "ledd_util.h"

void apply_timer_controls(const char *body, uint64_t t_ms) {
    int bval = 0, ival = 0;
    char sval[32];
    int touched = 0;

    pthread_mutex_lock(&g_state.mtx);
    int prev_active = g_state.timer_active;
    if (json_get_bool(body, "timerActive", &bval)) {
        g_state.timer_active = bval ? 1 : 0;
        touched = 1;
    }
    if (json_get_bool(body, "timerRinging", &bval)) {
        g_state.timer_ringing = bval ? 1 : 0;
        touched = 1;
    }
    if (json_get_int(body, "timerSec", &ival)) {
        g_state.timer_rem_sec = (ival < 0) ? 0 : ival;
        g_state.timer_sync_ms = t_ms;
        touched = 1;
    }
    if (json_get_int(body, "timerTotalSec", &ival)) {
        g_state.timer_total_sec = (ival < 1) ? 1 : ival;
        touched = 1;
    }
    if (json_get_str(body, "timerKind", sval, sizeof(sval))) {
        if (strcmp(sval, "alarm") == 0) g_state.timer_kind = 1;
        else if (strcmp(sval, "sleep") == 0) g_state.timer_kind = 2;
        else g_state.timer_kind = 0;
        touched = 1;
    }
    if (json_get_bool(body, "timerPeek", &bval) && bval) {
        g_state.timer_peek_until_ms = t_ms + 6000ULL;
        touched = 1;
    }
    if (g_state.timer_active && !prev_active) {
        g_state.timer_peek_until_ms = t_ms + 6000ULL;
    }
    if (touched) {
        g_state.timer_file_owned = 0;
    }
    if (!g_state.timer_active && !g_state.timer_ringing && touched) {
        g_state.timer_rem_sec = 0;
        g_state.timer_peek_until_ms = 0;
    }
    int active = g_state.timer_active, ringing = g_state.timer_ringing;
    int rem = g_state.timer_rem_sec, kind = g_state.timer_kind;
    pthread_mutex_unlock(&g_state.mtx);

    if (touched) {
        log_msg("api timer -> active=%d ringing=%d kind=%d rem=%ds", active, ringing, kind, rem);
    }
}

static void draw_bell(MatrixFrame frame, int cx, uint8_t b) {
    put_px(frame, cx, 2, b);
    put_px(frame, cx - 1, 3, b); put_px(frame, cx, 3, b); put_px(frame, cx + 1, 3, b);
    for (int y = 4; y <= 7; y++) {
        for (int x = cx - 2; x <= cx + 2; x++) {
            put_px(frame, x, y, (y == 4 || y == 7 || x == cx - 2 || x == cx + 2) ? b : (uint8_t)(b * 3 / 4));
        }
    }
    for (int x = cx - 3; x <= cx + 3; x++) put_px(frame, x, 8, b);
    put_px(frame, cx, 10, b);
    put_px(frame, cx - 1, 10, (uint8_t)(b / 2));
    put_px(frame, cx + 1, 10, (uint8_t)(b / 2));
}

void render_timer_matrix(MatrixFrame frame, int rem_sec, int total_sec,
                         int ringing, int kind, uint64_t t_ms) {
    if (ringing) {
        int wobble = ((t_ms / 160ULL) % 2ULL) ? 1 : -1;
        float flash = 0.55f + 0.45f * sinf((float)t_ms * 0.018f);
        uint8_t br = (uint8_t)(255.0f * flash);
        draw_bell(frame, 4 + wobble, br);
        const char *label = (kind == 1) ? "ALM" : "00:00";
        int lx = (kind == 1) ? 11 : 9;
        draw_text_5px_clipped(frame, label, lx, 4, 8, MATRIX_W - 1, br);
        for (int x = 0; x < MATRIX_W; x++) {
            float wave = 0.5f + 0.5f * sinf((float)x * 0.6f - (float)t_ms * 0.015f);
            put_px(frame, x, 14, (uint8_t)(40.0f + 215.0f * wave));
            put_px(frame, x, 15, (uint8_t)(25.0f + 160.0f * wave));
        }
        return;
    }

    if (rem_sec < 0) rem_sec = 0;
    int a = 0, b = 0;
    if (rem_sec >= 3600) {
        a = rem_sec / 3600;
        b = (rem_sec % 3600) / 60;
    } else {
        a = rem_sec / 60;
        b = rem_sec % 60;
    }
    if (a > 99) a = 99;
    /* Draw both digit groups at fixed x positions and blink only the colon:
       replacing ':' (1px wide) with a space (2px wide) used to shift the
       seconds digits one pixel left/right twice per second. */
    char left[8], right[8];
    snprintf(left, sizeof(left), "%02d", a);
    snprintf(right, sizeof(right), "%02d", b);
    int colon_on = ((t_ms / 500ULL) % 2ULL) == 0;
    draw_text_5px_clipped(frame, left, 3, 4, 0, MATRIX_W - 1, 250);
    if (colon_on) draw_text_5px_clipped(frame, ":", 11, 4, 0, MATRIX_W - 1, 250);
    draw_text_5px_clipped(frame, right, 13, 4, 0, MATRIX_W - 1, 250);

    if (kind == 2) {
        draw_text_5px_clipped(frame, "Z", 21, 0, 18, MATRIX_W - 1, 140);
    }

    int denom = (total_sec > 0) ? total_sec : 60;
    float frac = (float)rem_sec / (float)denom;
    if (frac < 0.0f) frac = 0.0f;
    if (frac > 1.0f) frac = 1.0f;
    int fill = (int)lroundf(frac * (float)MATRIX_W);
    for (int x = 0; x < MATRIX_W; x++) {
        uint8_t px = (x < fill) ? 230 : 28;
        put_px(frame, x, 14, px);
        put_px(frame, x, 15, (uint8_t)(px / 2));
    }
}

void render_ring_timer(RingFrame rgb, int rem_sec, int total_sec,
                       int ringing, uint64_t t_ms) {
    if (ringing) {
        float pulse = 0.45f + 0.55f * fabsf(sinf((float)t_ms * 0.0085f));
        for (int i = 0; i < RING_N; i++) {
            float wave = 0.5f + 0.5f * sinf((float)i * 0.52f - (float)t_ms * 0.012f);
            float v = (0.35f + 0.65f * wave) * pulse;
            rgb[i][0] = (uint8_t)(255.0f * v);
            rgb[i][1] = (uint8_t)(120.0f * v);
            rgb[i][2] = (uint8_t)(28.0f * v);
        }
        return;
    }

    int denom = (total_sec > 0 && rem_sec > 60) ? total_sec : 60;
    float frac = (float)rem_sec / (float)denom;
    if (frac < 0.0f) frac = 0.0f;
    if (frac > 1.0f) frac = 1.0f;
    float lit = frac * (float)RING_N;
    for (int i = 0; i < RING_N; i++) {
        float k = lit - (float)i;
        if (k < 0.0f) k = 0.0f;
        if (k > 1.0f) k = 1.0f;
        if (k > 0.01f) {
            if (rem_sec <= 10) {
                rgb[i][0] = (uint8_t)(255.0f * k);
                rgb[i][1] = (uint8_t)(90.0f * k);
                rgb[i][2] = (uint8_t)(25.0f * k);
            } else {
                rgb[i][0] = (uint8_t)(40.0f * k);
                rgb[i][1] = (uint8_t)(210.0f * k);
                rgb[i][2] = (uint8_t)(195.0f * k);
            }
        } else {
            rgb[i][0] = 6; rgb[i][1] = 16; rgb[i][2] = 18;
        }
    }
}
