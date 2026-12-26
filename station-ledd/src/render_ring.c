#include <math.h>
#include "ledd_config.h"
#include "ledd_render.h"

void hsv_to_rgb(float h, float s, float v, uint8_t *r, uint8_t *g, uint8_t *b) {
    h = fmodf(h, 360.0f);
    if (h < 0.0f) h += 360.0f;
    if (v < 0.0f) v = 0.0f;
    if (v > 1.0f) v = 1.0f;
    v = v * v; /* perceptual gamma for smooth LED fades */
    float c = v * s;
    float x = c * (1.0f - fabsf(fmodf(h / 60.0f, 2.0f) - 1.0f));
    float m = v - c;
    float rf = 0, gf = 0, bf = 0;
    if (h < 60.0f)       { rf = c; gf = x; bf = 0; }
    else if (h < 120.0f) { rf = x; gf = c; bf = 0; }
    else if (h < 180.0f) { rf = 0; gf = c; bf = x; }
    else if (h < 240.0f) { rf = 0; gf = x; bf = c; }
    else if (h < 300.0f) { rf = x; gf = 0; bf = c; }
    else                 { rf = c; gf = 0; bf = x; }
    *r = (uint8_t)fminf(255.0f, (rf + m) * 255.0f);
    *g = (uint8_t)fminf(255.0f, (gf + m) * 255.0f);
    *b = (uint8_t)fminf(255.0f, (bf + m) * 255.0f);
}

void render_ring_clock(RingFrame rgb, int ss, uint64_t t_ms) {
    float sec_frac = (float)ss + (float)(t_ms % 1000ULL) / 1000.0f;
    float pos = (sec_frac / 60.0f) * (float)RING_N;
    for (int i = 0; i < RING_N; i++) {
        float d = fabsf((float)i - pos);
        if (d > (float)RING_N * 0.5f) d = (float)RING_N - d;
        float glow = expf(-(d * d) / 2.2f);
        rgb[i][0] = (uint8_t)(4.0f + glow * 66.0f);
        rgb[i][1] = (uint8_t)(2.0f + glow * 148.0f);
        rgb[i][2] = (uint8_t)(12.0f + glow * 208.0f);
    }
}

void render_ring_visualizer(RingFrame rgb, const float bands[MATRIX_W], float hue_phase) {
    float bass = 0.0f;
    for (int i = 0; i < 5; i++) bass += bands[i];
    bass /= 5.0f;

    for (int i = 0; i < RING_N; i++) {
        int sym = (i < 12) ? i : (23 - i);
        float e = bands[sym * 2];
        float v = fminf(1.0f, 0.14f + 0.60f * e + 0.35f * bass);
        float hue = 185.0f + 135.0f * (0.5f + 0.5f * sinf(hue_phase + (float)sym * 0.28f));
        hsv_to_rgb(hue, 0.92f, v, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}

void render_ring_volume(RingFrame rgb, int level, uint64_t t_ms) {
    if (level <= 0) {
        float pulse = 0.5f + 0.5f * cosf((float)(t_ms % 1200ULL) / 1200.0f * 2.0f * PI_F);
        for (int i = 0; i < RING_N; i++) {
            rgb[i][0] = (uint8_t)(40.0f + 75.0f * pulse);
            rgb[i][1] = 4;
            rgb[i][2] = 6;
        }
        return;
    }

    int lit = (int)lroundf(((float)level / (float)VOL_STEPS) * (float)RING_N);
    if (lit < 1) lit = 1;
    if (lit > RING_N) lit = RING_N;

    for (int i = 0; i < RING_N; i++) {
        if (i < lit) {
            float frac = (float)i / (float)(RING_N - 1);
            float val = (level >= 19) ? 0.98f : 0.85f;
            float hue = (level >= 19)
                ? fmodf(frac * 360.0f + (float)(t_ms % 900ULL) * 0.4f, 360.0f)
                : (185.0f - frac * 185.0f);
            if (i == lit - 1) val = 1.0f;
            hsv_to_rgb(hue, 0.95f, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
        } else {
            rgb[i][0] = 3;
            rgb[i][1] = 4;
            rgb[i][2] = 8;
        }
    }
}

void render_ring_bt_pairing(RingFrame rgb, uint64_t t_ms) {
    float head = fmodf((float)t_ms * 0.011f, (float)RING_N);
    float breath = 0.22f + 0.14f * sinf((float)t_ms * 0.004f);
    for (int i = 0; i < RING_N; i++) {
        float d = (float)i - head;
        while (d < 0.0f) d += (float)RING_N;
        float tail = (d > (float)RING_N - 7.0f) ? ((d - ((float)RING_N - 7.0f)) / 7.0f) : 0.0f;
        float glow = fmaxf(breath, 0.25f + 0.75f * tail * tail);
        hsv_to_rgb(214.0f, 0.92f, fminf(1.0f, glow), &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}

void render_ring_bt_banner(RingFrame rgb, BtOverlayKind kind, uint64_t t_ms) {
    float pulse = 0.65f + 0.35f * sinf((float)t_ms * 0.008f);
    float hue = (kind == BT_OV_CONNECTED) ? 198.0f : ((kind == BT_OV_DISCONNECTED) ? 32.0f : 214.0f);
    float sat = (kind == BT_OV_DISCONNECTED) ? 0.55f : 0.90f;
    float val = (kind == BT_OV_DISCONNECTED) ? (0.42f * pulse) : (0.85f * pulse);
    for (int i = 0; i < RING_N; i++) {
        hsv_to_rgb(hue, sat, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}

void render_ring_cal(RingFrame rgb, uint64_t t_ms) {
    float head = fmodf((float)t_ms * 0.014f, (float)RING_N);
    for (int i = 0; i < RING_N; i++) {
        float d = fabsf((float)i - head);
        if (d > (float)RING_N * 0.5f) d = (float)RING_N - d;
        float glow = expf(-(d * d) / 4.5f);
        float hue = 175.0f - 135.0f * glow;
        hsv_to_rgb(hue, 0.90f, 0.18f + 0.82f * glow, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}

void render_ring_charlotte(RingFrame rgb, CharlotteState ch_state,
                           const float bands[MATRIX_W], uint64_t t_ms) {
    if (ch_state == CH_CONNECTING) {
        float pos = fmodf((float)(t_ms % 900ULL) / 900.0f * (float)RING_N, (float)RING_N);
        for (int i = 0; i < RING_N; i++) {
            float d = fabsf((float)i - pos);
            if (d > (float)RING_N * 0.5f) d = (float)RING_N - d;
            float g = expf(-(d * d) / 3.0f);
            hsv_to_rgb(195.0f + g * 65.0f, 0.95f, 0.12f + 0.88f * g, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
        }
    } else if (ch_state == CH_LISTENING) {
        float p = 0.5f + 0.5f * cosf((float)(t_ms % 1400ULL) / 1400.0f * 2.0f * PI_F);
        for (int i = 0; i < RING_N; i++) {
            float wave = 0.5f + 0.5f * sinf((float)i * 0.52f - (float)(t_ms % 1400ULL) / 1400.0f * 2.0f * PI_F);
            hsv_to_rgb(190.0f + 35.0f * wave, 0.95f, 0.45f + 0.50f * p, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
        }
    } else {
        float phase = (float)(t_ms % 2000ULL) / 2000.0f * 2.0f * PI_F;
        for (int i = 0; i < RING_N; i++) {
            int sym = (i < 12) ? i : (23 - i);
            float hue = 185.0f + 135.0f * (0.5f + 0.5f * sinf(phase + (float)i * 0.26f));
            float val = fminf(1.0f, 0.35f + 0.65f * bands[sym * 2]);
            hsv_to_rgb(hue, 0.95f, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
        }
    }
}
