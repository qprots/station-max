#include "ledd_chibi.h"

static void draw_walk_head(MatrixFrame frame, int cx, int top_y, int flip,
                           ChibiEye eye_mode, int mouth_mode, int tail_lift, int step) {
    int ty = tail_lift ? -1 : 0;
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 0, flip, (lx == 0 || lx == 1) ? 235 : 185);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 1, flip, (lx == 0 || lx == 1) ? 220 : 175);
    }
    put_chibi_px(frame, cx, top_y, -4, 2, flip, 255);
    put_chibi_px(frame, cx, top_y, -3, 2, flip, 155);
    put_chibi_px(frame, cx, top_y, -2, 2, flip, 155);
    put_chibi_px(frame, cx, top_y, -1, 2, flip, 145);
    put_chibi_px(frame, cx, top_y,  2, 2, flip, 145);
    put_chibi_px(frame, cx, top_y,  3, 2, flip, 145);

    put_chibi_px(frame, cx, top_y, -5, 3 + ty, flip, 140);
    put_chibi_px(frame, cx, top_y, -4, 3 + ty, flip, 145);
    put_chibi_px(frame, cx, top_y, -3, 3, flip, 125);
    put_chibi_px(frame, cx, top_y,  4, 3, flip, 115);

    put_chibi_px(frame, cx, top_y, -5, 4 + ty, flip, 125);
    put_chibi_px(frame, cx, top_y, -3, 4, flip, 115);
    put_chibi_px(frame, cx, top_y,  4, 4, flip, 110);

    put_chibi_px(frame, cx, top_y, (step == 1 || step == 3) ? -4 : -5, 5 + ty, flip, 95);
    put_chibi_px(frame, cx, top_y, -3, 5, flip, 100);
    put_chibi_px(frame, cx, top_y,  4, 5, flip, 95);

    if (eye_mode == EYE_BLINK) {
        put_chibi_px(frame, cx, top_y, -1, 5, flip, 200);
        put_chibi_px(frame, cx, top_y,  2, 5, flip, 200);
    } else {
        put_chibi_px(frame, cx, top_y, -1, 4, flip, 255);
        put_chibi_px(frame, cx, top_y, -1, 5, flip, 225);
        put_chibi_px(frame, cx, top_y,  2, 4, flip, 255);
        put_chibi_px(frame, cx, top_y,  2, 5, flip, 225);
    }

    put_chibi_px(frame, cx, top_y, -2, 6, flip, 115);
    put_chibi_px(frame, cx, top_y,  3, 6, flip, 110);
    if (mouth_mode >= 3) {
        put_chibi_px(frame, cx, top_y, 0, 6, flip, 170);
        put_chibi_px(frame, cx, top_y, 1, 6, flip, 255);
        put_chibi_px(frame, cx, top_y, 2, 6, flip, 170);
    } else if (mouth_mode == 2) {
        put_chibi_px(frame, cx, top_y, 1, 6, flip, 225);
    } else {
        put_chibi_px(frame, cx, top_y, 1, 6, flip, 175);
    }
    put_chibi_px(frame, cx, top_y, -1, 7, flip, 95);
    put_chibi_px(frame, cx, top_y,  0, 7, flip, 105);
    put_chibi_px(frame, cx, top_y,  1, 7, flip, 95);
}

static void draw_walk_body(MatrixFrame frame, int cx, int top_y, int flip, int step) {
    int skirt_lag = (step == 0 || step == 2) ? -1 : 0;
    for (int lx = -1; lx <= 1; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 8, flip, (lx == 0) ? 225 : 205);
    }
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 9, flip, (lx == 0) ? 235 : 215);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx + skirt_lag, 10, flip, (lx == 0) ? 255 : 235);
    }

    if (step == 0) {
        put_chibi_px(frame, cx, top_y, -2, 8, flip, 180);
        put_chibi_px(frame, cx, top_y,  3, 8, flip, 200);
        put_chibi_px(frame, cx, top_y, -2, 11, flip, 190);
        put_chibi_px(frame, cx, top_y, -2, 12, flip, 210);
        put_chibi_px(frame, cx, top_y,  2, 11, flip, 195);
        put_chibi_px(frame, cx, top_y,  2, 12, flip, 215);
    } else if (step == 1) {
        put_chibi_px(frame, cx, top_y, -2, 8, flip, 185);
        put_chibi_px(frame, cx, top_y,  2, 8, flip, 195);
        put_chibi_px(frame, cx, top_y,  0, 11, flip, 195);
        put_chibi_px(frame, cx, top_y,  0, 12, flip, 215);
        put_chibi_px(frame, cx, top_y, -1, 12, flip, 185);
    } else if (step == 2) {
        put_chibi_px(frame, cx, top_y, -3, 8, flip, 180);
        put_chibi_px(frame, cx, top_y,  2, 8, flip, 200);
        put_chibi_px(frame, cx, top_y, -1, 11, flip, 190);
        put_chibi_px(frame, cx, top_y, -1, 12, flip, 210);
        put_chibi_px(frame, cx, top_y,  2, 11, flip, 195);
        put_chibi_px(frame, cx, top_y,  1, 12, flip, 215);
    } else {
        put_chibi_px(frame, cx, top_y, -2, 8, flip, 185);
        put_chibi_px(frame, cx, top_y,  2, 8, flip, 195);
        put_chibi_px(frame, cx, top_y,  0, 11, flip, 195);
        put_chibi_px(frame, cx, top_y,  0, 12, flip, 215);
        put_chibi_px(frame, cx, top_y,  1, 12, flip, 185);
    }
}

void draw_chibi_walk(MatrixFrame frame, int cx, int top_y, int flip,
                     ChibiEye eye_mode, int mouth_mode, int tail_lift, int walk_step) {
    int step = walk_step & 3;
    draw_walk_head(frame, cx, top_y, flip, eye_mode, mouth_mode, tail_lift, step);
    draw_walk_body(frame, cx, top_y, flip, step);
}
