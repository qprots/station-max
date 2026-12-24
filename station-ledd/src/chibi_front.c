#include "ledd_chibi.h"

static void draw_front_head(MatrixFrame frame, int cx, int top_y, int tail_lift) {
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 0, 0, (lx == -1 || lx == 0) ? 235 : 185);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 1, 0, (lx == -1 || lx == 0) ? 220 : 175);
    }
    put_chibi_px(frame, cx, top_y, -4, 2, 0, 255);
    put_chibi_px(frame, cx, top_y, -3, 2, 0, 145);
    put_chibi_px(frame, cx, top_y,  0, 2, 0, 125);
    put_chibi_px(frame, cx, top_y,  3, 2, 0, 145);
    put_chibi_px(frame, cx, top_y,  4, 2, 0, 255);

    put_chibi_px(frame, cx, top_y, -4, 3, 0, 115);
    put_chibi_px(frame, cx, top_y,  4, 3, 0, 115);
    put_chibi_px(frame, cx, top_y, -4, 4, 0, 105);
    put_chibi_px(frame, cx, top_y,  4, 4, 0, 105);
    put_chibi_px(frame, cx, top_y, -4, 5, 0, 85);
    put_chibi_px(frame, cx, top_y,  4, 5, 0, 85);

    int ty = tail_lift ? -1 : 0;
    put_chibi_px(frame, cx, top_y, -5, 3 + ty, 0, 140);
    put_chibi_px(frame, cx, top_y,  5, 3 + ty, 0, 140);
    put_chibi_px(frame, cx, top_y, -5, 4 + ty, 0, 125);
    put_chibi_px(frame, cx, top_y,  5, 4 + ty, 0, 125);
    put_chibi_px(frame, cx, top_y, -5, 5 + ty, 0, 95);
    put_chibi_px(frame, cx, top_y,  5, 5 + ty, 0, 95);

    put_chibi_px(frame, cx, top_y, -3, 6, 0, 110);
    put_chibi_px(frame, cx, top_y,  3, 6, 0, 110);
    put_chibi_px(frame, cx, top_y, -1, 7, 0, 95);
    put_chibi_px(frame, cx, top_y,  0, 7, 0, 105);
    put_chibi_px(frame, cx, top_y,  1, 7, 0, 95);
}

static void draw_front_face(MatrixFrame frame, int cx, int top_y, const ChibiPoseParams *p) {
    int ey = (p->eye == EYE_OPEN && p->gaze_y < 0) ? 3 : 4;
    if (p->eye == EYE_BLINK) {
        put_chibi_px(frame, cx, top_y, -2, 5, 0, 200);
        put_chibi_px(frame, cx, top_y,  2, 5, 0, 200);
    } else if (p->eye == EYE_HAPPY) {
        put_chibi_px(frame, cx, top_y, -2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -3, 5, 0, 210);
        put_chibi_px(frame, cx, top_y, -1, 5, 0, 210);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  1, 5, 0, 210);
        put_chibi_px(frame, cx, top_y,  3, 5, 0, 210);
    } else if (p->eye == EYE_WINK) {
        put_chibi_px(frame, cx, top_y, -2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -2, 5, 0, 225);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  1, 5, 0, 205);
        put_chibi_px(frame, cx, top_y,  3, 5, 0, 205);
    } else {
        put_chibi_px(frame, cx, top_y, -2, ey,     0, 255);
        put_chibi_px(frame, cx, top_y, -2, ey + 1, 0, 225);
        put_chibi_px(frame, cx, top_y,  2, ey,     0, 255);
        put_chibi_px(frame, cx, top_y,  2, ey + 1, 0, 225);
    }

    if (p->blush && p->eye == EYE_OPEN) {
        put_chibi_px(frame, cx, top_y, -3, 5, 0, 65);
        put_chibi_px(frame, cx, top_y,  3, 5, 0, 65);
    }

    if (p->mouth == 1) {
        put_chibi_px(frame, cx, top_y, -1, 6, 0, 145);
        put_chibi_px(frame, cx, top_y,  0, 6, 0, 215);
        put_chibi_px(frame, cx, top_y,  1, 6, 0, 145);
    } else if (p->mouth == 2) {
        put_chibi_px(frame, cx, top_y, 0, 6, 0, 225);
    } else if (p->mouth == 3) {
        put_chibi_px(frame, cx, top_y, -1, 6, 0, 170);
        put_chibi_px(frame, cx, top_y,  0, 6, 0, 255);
        put_chibi_px(frame, cx, top_y,  1, 6, 0, 170);
    } else {
        put_chibi_px(frame, cx, top_y, 0, 6, 0, 175);
    }
}

static void draw_front_arms(MatrixFrame frame, int cx, int top_y, const ChibiPoseParams *p) {
    if (p->action == ACT_WAVE) {
        put_chibi_px(frame, cx, top_y, -3, 8, 0, 185);
        put_chibi_px(frame, cx, top_y,  3, 8, 0, 200);
        put_chibi_px(frame, cx, top_y,  4, 7, 0, 220);
        put_chibi_px(frame, cx, top_y,  5, (p->wave_frame & 1) ? 7 : 6, 0, 235);
    } else if (p->action == ACT_HEART) {
        put_chibi_px(frame, cx, top_y, -3, 8, 0, 205);
        put_chibi_px(frame, cx, top_y, -4, 7, 0, 225);
        put_chibi_px(frame, cx, top_y,  3, 8, 0, 205);
        put_chibi_px(frame, cx, top_y,  4, 7, 0, 225);
    } else if (p->action == ACT_DANCE) {
        int left_up = ((p->dance_beat & 2) == 0);
        put_chibi_px(frame, cx, top_y, left_up ? -3 : 3, 8, 0, 205);
        put_chibi_px(frame, cx, top_y, left_up ? -4 : 4, 7, 0, 225);
        put_chibi_px(frame, cx, top_y, left_up ? 3 : -3, 9, 0, 190);
    } else if (p->action == ACT_THINK) {
        put_chibi_px(frame, cx, top_y, -3, 8, 0, 180);
        put_chibi_px(frame, cx, top_y,  2, 7, 0, 205);
        put_chibi_px(frame, cx, top_y,  3, 8, 0, 195);
    } else if (p->action == ACT_WINK) {
        put_chibi_px(frame, cx, top_y, -3, 8, 0, 185);
        put_chibi_px(frame, cx, top_y,  3, 8, 0, 205);
        put_chibi_px(frame, cx, top_y,  4, 7, 0, 215);
    } else {
        put_chibi_px(frame, cx, top_y, -3, 8, 0, 185);
        put_chibi_px(frame, cx, top_y,  3, 8, 0, 185);
    }
}

static void draw_front_body(MatrixFrame frame, int cx, int top_y, const ChibiPoseParams *p) {
    int sway = 0;
    if (p->action == ACT_DANCE) {
        if ((p->dance_beat & 3) == 1) sway = 1;
        else if ((p->dance_beat & 3) == 3) sway = -1;
    }
    for (int lx = -1; lx <= 1; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 8, 0, (lx == 0) ? 225 : 205);
    }
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx + sway, 9, 0, (lx == 0) ? 235 : 215);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx + sway, 10, 0, (lx == 0) ? 255 : 235);
    }

    draw_front_arms(frame, cx, top_y, p);

    if (p->action == ACT_HEART && top_y <= 1) {
        put_chibi_px(frame, cx, top_y, -1, 11, 0, 195);
        put_chibi_px(frame, cx, top_y,  1, 11, 0, 195);
        put_chibi_px(frame, cx, top_y, -2, 12, 0, 210);
        put_chibi_px(frame, cx, top_y,  2, 12, 0, 210);
    } else if (p->action == ACT_DANCE) {
        int lift_l = ((p->dance_beat & 2) == 0);
        put_chibi_px(frame, cx, top_y, -1, 11, 0, 190);
        if (!lift_l) put_chibi_px(frame, cx, top_y, -1, 12, 0, 210);
        put_chibi_px(frame, cx, top_y,  1, 11, 0, 190);
        if (lift_l) put_chibi_px(frame, cx, top_y,  1, 12, 0, 210);
    } else {
        put_chibi_px(frame, cx, top_y, -1, 11, 0, 190);
        put_chibi_px(frame, cx, top_y,  1, 11, 0, 190);
        put_chibi_px(frame, cx, top_y, -1, 12, 0, 210);
        put_chibi_px(frame, cx, top_y,  1, 12, 0, 210);
    }
}

void draw_chibi_front(MatrixFrame frame, const ChibiPoseParams *p) {
    int top_y = 2 + p->dy;
    draw_front_head(frame, p->cx, top_y, p->tail_lift);
    draw_front_face(frame, p->cx, top_y, p);
    draw_front_body(frame, p->cx, top_y, p);
}
