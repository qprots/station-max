#include <math.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_text.h"
#include "res_knob.h"

static void draw_vol_digits(MatrixFrame frame, int level, int bounce_dy) {
    int ny = 1 + bounce_dy;
    if (ny < 0) ny = 0;
    if (level >= 10) {
        draw_small_digit_3x5(frame, level / 10, 17, ny, 255);
        draw_small_digit_3x5(frame, level % 10, 21, ny, 255);
    } else {
        draw_small_digit_3x5(frame, level, 20, ny, 255);
    }
}

static void draw_vol_bar(MatrixFrame frame, int level) {
    put_px(frame, 1, 15, 65);
    put_px(frame, 22, 15, 65);
    for (int s = 0; s < VOL_STEPS; s++) {
        int x = 2 + s;
        if (s < level) {
            uint8_t v = (s == level - 1) ? 255 : (uint8_t)(135 + (s * 100) / VOL_STEPS);
            put_px(frame, x, 14, (s == level - 1) ? 255 : (uint8_t)(v / 2));
            put_px(frame, x, 15, v);
        } else {
            put_px(frame, x, 15, 22);
        }
    }
}

void draw_vol_knob_and_hud(MatrixFrame frame, int level, float knob_angle_deg,
                           int bounce_dy, int spinning_fast, uint64_t t_ms) {
    draw_vol_digits(frame, level, bounce_dy);

    for (int i = 0; i < KNOB_RIM_COUNT; i++) {
        put_px(frame, KNOB_CX + KNOB_RIM_OFFSETS[i][0],
               KNOB_CY + KNOB_RIM_OFFSETS[i][1], 145);
    }
    for (int dy = -1; dy <= 1; dy++) {
        for (int dx = -1; dx <= 1; dx++) {
            put_px(frame, KNOB_CX + dx, KNOB_CY + dy, (dx == 0 && dy == 0) ? 115 : 42);
        }
    }
    put_px(frame, KNOB_CX - 1, 12, 78);
    put_px(frame, KNOB_CX,     12, 92);
    put_px(frame, KNOB_CX + 1, 12, 78);
    put_px(frame, KNOB_CX - 3, 11, 50);
    put_px(frame, KNOB_CX + 3, 11, (level >= 18) ? 160 : 72);

    float rad = knob_angle_deg * (PI_F / 180.0f);
    int px = KNOB_CX + (int)lroundf(cosf(rad) * 2.0f);
    int py = KNOB_CY + (int)lroundf(sinf(rad) * 2.0f);
    int ix = KNOB_CX + (int)lroundf(cosf(rad) * 1.0f);
    int iy = KNOB_CY + (int)lroundf(sinf(rad) * 1.0f);
    put_px(frame, ix, iy, 195);
    put_px(frame, px, py, 255);

    if (spinning_fast) {
        int ph = (int)((t_ms / 75ULL) % 4ULL);
        uint8_t s1 = (ph & 1) ? 235 : 95;
        uint8_t s2 = (ph & 1) ? 95 : 235;
        put_px(frame, 19, 8, (ph == 0 || ph == 2) ? s1 : 55);
        put_px(frame, 20, 9, (ph == 1 || ph == 3) ? s2 : 70);
        put_px(frame, 19, 10, (ph == 0 || ph == 2) ? s2 : 55);
        put_px(frame, 21, 7 + (ph & 1), s1);
    }

    draw_vol_bar(frame, level);
}

static void draw_turn_head(MatrixFrame frame, int cx, int top_y, ChibiEye eye_mode,
                           int mouth_mode, int tail_lift) {
    int ty = tail_lift ? -1 : 0;
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 0, 0, (lx == 0 || lx == 1) ? 235 : 185);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 1, 0, (lx == 0 || lx == 1) ? 220 : 175);
    }
    put_chibi_px(frame, cx, top_y, -4, 2, 0, 255);
    put_chibi_px(frame, cx, top_y, -3, 2, 0, 155);
    put_chibi_px(frame, cx, top_y, -2, 2, 0, 155);
    put_chibi_px(frame, cx, top_y, -1, 2, 0, 145);
    put_chibi_px(frame, cx, top_y,  2, 2, 0, 145);
    put_chibi_px(frame, cx, top_y,  3, 2, 0, 145);

    put_chibi_px(frame, cx, top_y, -5, 3 + ty, 0, 140);
    put_chibi_px(frame, cx, top_y, -4, 3 + ty, 0, 145);
    put_chibi_px(frame, cx, top_y, -3, 3,      0, 125);
    put_chibi_px(frame, cx, top_y,  4, 3,      0, 115);
    put_chibi_px(frame, cx, top_y, -5, 4 + ty, 0, 125);
    put_chibi_px(frame, cx, top_y, -3, 4,      0, 115);
    put_chibi_px(frame, cx, top_y,  4, 4,      0, 110);
    put_chibi_px(frame, cx, top_y, -5, 5 + ty, 0, 95);
    put_chibi_px(frame, cx, top_y, -3, 5,      0, 100);
    put_chibi_px(frame, cx, top_y,  4, 5,      0, 95);

    if (eye_mode == EYE_HAPPY) {
        put_chibi_px(frame, cx, top_y, -1, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -2, 5, 0, 210);
        put_chibi_px(frame, cx, top_y,  0, 5, 0, 210);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  1, 5, 0, 210);
        put_chibi_px(frame, cx, top_y,  3, 5, 0, 210);
    } else if (eye_mode == EYE_BLINK) {
        put_chibi_px(frame, cx, top_y, -1, 5, 0, 200);
        put_chibi_px(frame, cx, top_y,  2, 5, 0, 200);
    } else if (eye_mode == EYE_WIDE) {
        put_chibi_px(frame, cx, top_y, -1, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -1, 5, 0, 255);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  2, 5, 0, 255);
        put_chibi_px(frame, cx, top_y,  3, 4, 0, 150);
    } else {
        put_chibi_px(frame, cx, top_y, -1, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -1, 5, 0, 225);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  2, 5, 0, 225);
    }

    put_chibi_px(frame, cx, top_y, -2, 6, 0, 115);
    put_chibi_px(frame, cx, top_y,  3, 6, 0, 110);
    if (mouth_mode >= 3) {
        put_chibi_px(frame, cx, top_y, 1, 6, 0, 255);
        put_chibi_px(frame, cx, top_y, 0, 6, 0, 175);
        put_chibi_px(frame, cx, top_y, 2, 6, 0, 175);
    } else if (mouth_mode == 2) {
        put_chibi_px(frame, cx, top_y, 1, 6, 0, 225);
    } else {
        put_chibi_px(frame, cx, top_y, 1, 6, 0, 175);
    }
    put_chibi_px(frame, cx, top_y, -1, 7, 0, 95);
    put_chibi_px(frame, cx, top_y,  0, 7, 0, 105);
    put_chibi_px(frame, cx, top_y,  1, 7, 0, 95);
}

void draw_chibi_turn_knob(MatrixFrame frame, int cx, int top_y, int hand_y,
                          ChibiEye eye_mode, int mouth_mode, int sweat,
                          int tail_lift, uint64_t t_ms) {
    for (int sx = cx - 2; sx <= cx + 2; sx++) {
        put_px(frame, sx, 13, (sx == cx) ? 42 : 24);
    }
    draw_turn_head(frame, cx, top_y, eye_mode, mouth_mode, tail_lift);

    for (int lx = -1; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 8, 0, (lx == 0 || lx == 1) ? 230 : 205);
    }
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 9, 0, (lx == 0) ? 235 : 215);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 10, 0, (lx == 0) ? 255 : 235);
    }

    put_chibi_px(frame, cx, top_y, -2, 8, 0, 185);
    if (hand_y >= 0) {
        put_px(frame, 10, hand_y, 210);
        put_px(frame, 11, hand_y, 225);
        put_px(frame, 12, hand_y, 240);
        put_px(frame, 13, hand_y, 255);
    } else {
        put_chibi_px(frame, cx, top_y, 3, 8, 0, 195);
    }

    put_chibi_px(frame, cx, top_y, -1, 11, 0, 190);
    put_chibi_px(frame, cx, top_y,  1, 11, 0, 195);
    put_chibi_px(frame, cx, top_y, -1, 12, 0, 210);
    put_chibi_px(frame, cx, top_y,  2, 12, 0, 215);

    if (sweat) {
        int sy = ((t_ms / 130ULL) & 1ULL) ? 2 : 3;
        put_px(frame, cx + 5, sy,     245);
        put_px(frame, cx + 5, sy + 1, 165);
    }
}
