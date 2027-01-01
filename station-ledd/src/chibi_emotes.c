#include <math.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_text.h"
#include "ledd_util.h"

uint32_t chibi_rand(uint32_t *state) {
    uint32_t x = *state;
    if (x == 0) x = 0xC4A7107Eu;
    x ^= x << 13;
    x ^= x >> 17;
    x ^= x << 5;
    *state = x;
    return x;
}

void put_chibi_px(MatrixFrame frame, int cx, int top_y, int lx, int ly, int flip, uint8_t v) {
    int px = cx + (flip ? -lx : lx);
    int py = top_y + ly;
    put_px(frame, px, py, v);
}

void draw_chibi_shadow(MatrixFrame frame, int cx, int dy) {
    if (dy <= -2) {
        put_px(frame, cx - 1, 15, 24);
        put_px(frame, cx,     15, 30);
        put_px(frame, cx + 1, 15, 24);
    } else if (dy == -1) {
        put_px(frame, cx - 2, 15, 26);
        put_px(frame, cx - 1, 15, 36);
        put_px(frame, cx,     15, 38);
        put_px(frame, cx + 1, 15, 36);
        put_px(frame, cx + 2, 15, 26);
    } else {
        put_px(frame, cx - 3, 15, 24);
        put_px(frame, cx - 2, 15, 34);
        put_px(frame, cx - 1, 15, 42);
        put_px(frame, cx,     15, 44);
        put_px(frame, cx + 1, 15, 42);
        put_px(frame, cx + 2, 15, 34);
        put_px(frame, cx + 3, 15, 24);
    }
}

void draw_emote_heart(MatrixFrame frame, int x0, int y0, float intensity) {
    static const uint8_t rows[4] = { 0x0A, 0x1F, 0x0E, 0x04 };
    intensity = clampf(intensity, 0.0f, 1.0f);
    if (intensity <= 0.05f) return;
    for (int ry = 0; ry < 4; ry++) {
        for (int rx = 0; rx < 5; rx++) {
            if (rows[ry] & (1U << (4 - rx))) {
                int is_center = (ry == 1 && (rx == 1 || rx == 2 || rx == 3)) || (ry == 2 && rx == 2);
                uint8_t v = (uint8_t)((is_center ? 255.0f : 205.0f) * intensity);
                put_px(frame, x0 + rx, y0 + ry, v);
            }
        }
    }
}

void draw_emote_sparkle(MatrixFrame frame, int cx, int cy, int phase, float intensity) {
    intensity = clampf(intensity, 0.0f, 1.0f);
    if (intensity <= 0.05f) return;
    uint8_t core = (uint8_t)(255.0f * intensity);
    uint8_t arm = (uint8_t)(155.0f * intensity);
    put_px(frame, cx, cy, core);
    if ((phase & 1) == 0) {
        put_px(frame, cx - 1, cy, arm);
        put_px(frame, cx + 1, cy, arm);
        put_px(frame, cx, cy - 1, arm);
        put_px(frame, cx, cy + 1, arm);
    }
}

void draw_emote_note(MatrixFrame frame, int x0, int y0, float intensity) {
    static const uint8_t rows[5] = { 0x03, 0x02, 0x02, 0x0E, 0x0C };
    intensity = clampf(intensity, 0.0f, 1.0f);
    if (intensity <= 0.05f) return;
    uint8_t v = (uint8_t)(245.0f * intensity);
    for (int ry = 0; ry < 5; ry++) {
        for (int rx = 0; rx < 4; rx++) {
            if (rows[ry] & (1U << (3 - rx))) {
                put_px(frame, x0 + rx, y0 + ry, v);
            }
        }
    }
}

void draw_emote_think(MatrixFrame frame, int bx, int dir, uint64_t t_ms) {
    int xs[3] = { bx, bx + dir * 2, bx + dir * 4 };
    int ys[3] = { 6, 4, 2 };
    float phase = (float)(t_ms % 1200ULL) / 1200.0f * 2.0f * PI_F;
    for (int i = 0; i < 3; i++) {
        float p = 0.55f + 0.45f * sinf(phase - (float)i * 1.15f);
        uint8_t v = (uint8_t)(155.0f + 95.0f * p);
        put_px(frame, xs[i], ys[i], v);
        if (i == 2) {
            put_px(frame, xs[i] + dir, ys[i], (uint8_t)(v * 0.72f));
        }
    }
}
