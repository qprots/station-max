#include <math.h>
#include "ledd_config.h"
#include "ledd_render.h"
#include "ledd_text.h"

static void draw_bt_rune(MatrixFrame frame, uint8_t rune_b) {
    for (int y = 2; y <= 13; y++) put_px(frame, 5, y, rune_b);
    put_px(frame, 6, 3, rune_b); put_px(frame, 7, 4, rune_b); put_px(frame, 8, 5, rune_b);
    put_px(frame, 7, 6, rune_b); put_px(frame, 6, 7, rune_b);
    put_px(frame, 6, 8, rune_b); put_px(frame, 7, 9, rune_b); put_px(frame, 8, 10, rune_b);
    put_px(frame, 7, 11, rune_b); put_px(frame, 6, 12, rune_b);
    put_px(frame, 4, 6, rune_b); put_px(frame, 3, 5, rune_b); put_px(frame, 2, 4, rune_b);
    put_px(frame, 4, 9, rune_b); put_px(frame, 3, 10, rune_b); put_px(frame, 2, 11, rune_b);
}

void render_bt_matrix(MatrixFrame frame, BtOverlayKind kind, uint64_t t_ms) {
    uint8_t rune_b = (kind == BT_OV_DISCONNECTED) ? 110 : 255;
    if (kind == BT_OV_PAIRING) {
        float pulse = 0.65f + 0.35f * sinf((float)t_ms * 0.007f);
        rune_b = (uint8_t)(255.0f * pulse);
    }
    draw_bt_rune(frame, rune_b);

    if (kind == BT_OV_PAIRING) {
        int wave = (int)((t_ms / 240ULL) % 3ULL);
        for (int w = 0; w < 3; w++) {
            float a = (w == wave) ? 1.0f : ((w == (wave + 2) % 3) ? 0.38f : 0.14f);
            uint8_t b = (uint8_t)(220.0f * a);
            int ax = 11 + w * 2;
            put_px(frame, ax, 4, b);
            put_px(frame, ax + 1, 5, b);
            put_px(frame, ax + 1, 6, b);
            put_px(frame, ax, 7, b);
        }
        draw_text_5px_clipped(frame, "BT", 12, 9, 12, 24, 210);
        int dot = (int)((t_ms / 300ULL) % 3ULL);
        for (int d = 0; d < 3; d++) {
            put_px(frame, 20 + d * 2, 13, (d == dot) ? 255 : 40);
        }
    } else if (kind == BT_OV_CONNECTED) {
        draw_text_5px_clipped(frame, "OK", 13, 5, 12, 24, 255);
    } else if (kind == BT_OV_DISCONNECTED) {
        draw_text_5px_clipped(frame, "OFF", 12, 5, 11, 24, 220);
    } else {
        draw_text_5px_clipped(frame, "PAIR", 11, 5, 11, 24, 220);
        int dot = (int)((t_ms / 280ULL) % 3ULL);
        for (int d = 0; d < 3; d++) {
            put_px(frame, 13 + d * 3, 12, (d == dot) ? 255 : 35);
        }
    }
}

void render_cal_matrix(MatrixFrame frame, uint64_t t_ms) {
    draw_text_5px_clipped(frame, "CAL", 7, 0, 0, MATRIX_W - 1, 235);
    float sweep = fmodf((float)t_ms * 0.016f, (float)(MATRIX_W * 2 - 2));
    float head = (sweep < (float)MATRIX_W) ? sweep : (float)(MATRIX_W * 2 - 2) - sweep;
    for (int x = 0; x < MATRIX_W; x++) {
        float d = fabsf((float)x - head);
        float glow = expf(-(d * d) / 4.2f);
        float wave = sinf((float)x * 0.45f - (float)t_ms * 0.012f);
        int wy = 11 + (int)lroundf(wave * (2.5f + 1.5f * glow));
        if (wy < 6) wy = 6;
        if (wy >= MATRIX_H) wy = MATRIX_H - 1;
        put_px(frame, x, wy, (uint8_t)(95.0f + 160.0f * glow));
        if (glow > 0.35f) {
            put_px(frame, x, wy - 1, (uint8_t)(120.0f * glow));
            put_px(frame, x, wy + 1, (uint8_t)(120.0f * glow));
        }
        put_px(frame, x, 15, (uint8_t)(30.0f + 190.0f * glow));
    }
}

void render_mic_overlay(MatrixFrame frame, int muted, uint64_t t_ms) {
    for (int y = 2; y <= 7; y++) {
        for (int x = 4; x <= 6; x++) put_px(frame, x, y, 255);
    }
    put_px(frame, 5, 1, 220);
    put_px(frame, 2, 6, 180); put_px(frame, 2, 7, 180); put_px(frame, 2, 8, 180);
    put_px(frame, 8, 6, 180); put_px(frame, 8, 7, 180); put_px(frame, 8, 8, 180);
    for (int x = 3; x <= 7; x++) put_px(frame, x, 9, 200);
    put_px(frame, 5, 10, 200); put_px(frame, 5, 11, 200);
    for (int x = 3; x <= 7; x++) put_px(frame, x, 12, 220);

    if (muted) {
        for (int d = 0; d < 10; d++) {
            int sx = 1 + d, sy = 2 + d;
            if (sx <= 9 && sy <= 11) {
                frame[sy][sx] = 255;
                if (sx + 1 <= 9) frame[sy][sx + 1] = 100;
            }
        }
        draw_text_5px_clipped(frame, "OFF", 12, 5, 12, 24, 255);
    } else {
        float pulse = 0.6f + 0.4f * cosf((float)(t_ms % 800ULL) / 800.0f * 2.0f * PI_F);
        draw_text_5px_clipped(frame, "ON", 14, 5, 14, 24, (uint8_t)(255.0f * pulse));
    }
}
