#include <math.h>
#include "ledd_chibi.h"
#include "ledd_config.h"

void draw_chibi_back(MatrixFrame frame, int cx, int top_y, int tail_lift) {
    int ty = tail_lift ? -1 : 0;

    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 0, 0, (lx == 0) ? 240 : 190);
    }
    for (int lx = -3; lx <= 3; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 1, 0, (lx == 0) ? 235 : 190);
        put_chibi_px(frame, cx, top_y, lx, 2, 0, 185);
        put_chibi_px(frame, cx, top_y, lx, 3, 0, 175);
        put_chibi_px(frame, cx, top_y, lx, 4, 0, 165);
    }
    put_chibi_px(frame, cx, top_y, -4, 2, 0, 255);
    put_chibi_px(frame, cx, top_y,  4, 2, 0, 255);

    put_chibi_px(frame, cx, top_y, -5, 3 + ty, 0, 150);
    put_chibi_px(frame, cx, top_y, -4, 3 + ty, 0, 155);
    put_chibi_px(frame, cx, top_y,  4, 3 + ty, 0, 155);
    put_chibi_px(frame, cx, top_y,  5, 3 + ty, 0, 150);
    put_chibi_px(frame, cx, top_y, -5, 4 + ty, 0, 130);
    put_chibi_px(frame, cx, top_y,  5, 4 + ty, 0, 130);
    put_chibi_px(frame, cx, top_y, -5, 5 + ty, 0, 115);
    put_chibi_px(frame, cx, top_y,  5, 5 + ty, 0, 115);

    for (int lx = -2; lx <= 2; lx++) put_chibi_px(frame, cx, top_y, lx, 5, 0, 150);
    for (int lx = -1; lx <= 1; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 6, 0, 135);
        put_chibi_px(frame, cx, top_y, lx, 7, 0, 145);
    }
    put_chibi_px(frame, cx, top_y, -4, 8, 0, 200);
    put_chibi_px(frame, cx, top_y,  4, 8, 0, 200);
    for (int lx = -2; lx <= 2; lx++) put_chibi_px(frame, cx, top_y, lx, 8, 0, 210);
    for (int lx = -3; lx <= 3; lx++) put_chibi_px(frame, cx, top_y, lx, 9, 0, 225);
    for (int lx = -4; lx <= 4; lx++) put_chibi_px(frame, cx, top_y, lx, 10, 0, 245);

    put_chibi_px(frame, cx, top_y, -1, 11, 0, 195);
    put_chibi_px(frame, cx, top_y,  1, 11, 0, 195);
    put_chibi_px(frame, cx, top_y,  0, 12, 0, 195);
}

static void draw_pose_emote(MatrixFrame frame, const ChibiPoseParams *p, int cx) {
    int on_right = (cx <= 12);
    if (p->action == ACT_HEART) {
        float inten = 1.0f;
        if (p->prog < 0.12f) inten = p->prog / 0.12f;
        else if (p->prog > 0.85f) inten = (1.0f - p->prog) / 0.15f;
        int hx = on_right ? (cx + 7) : (cx - 11);
        int hy = (int)lroundf(5.0f - p->prog * 5.0f);
        if (hx < 0) hx = 0;
        if (hx > MATRIX_W - 5) hx = MATRIX_W - 5;
        if (hy < 0) hy = 0;
        draw_emote_heart(frame, hx, hy, inten);
    } else if (p->action == ACT_DANCE) {
        int nx = on_right ? (cx + 7) : (cx - 10);
        int ny = (p->dance_beat & 1) ? 1 : 3;
        if (nx < 0) nx = 0;
        if (nx > MATRIX_W - 4) nx = MATRIX_W - 4;
        draw_emote_note(frame, nx, ny, 0.95f);
        int sx = on_right ? (cx - 7) : (cx + 7);
        draw_emote_sparkle(frame, sx, (p->dance_beat & 1) ? 2 : 1, p->dance_beat, 0.78f);
    } else if (p->action == ACT_WAVE) {
        draw_emote_sparkle(frame, on_right ? (cx + 7) : (cx - 7), 2, p->wave_frame, 0.95f);
    } else if (p->action == ACT_WINK) {
        draw_emote_sparkle(frame, on_right ? (cx + 7) : (cx - 7), 2, (int)(p->t_ms / 240ULL), 0.95f);
    } else if (p->action == ACT_TWIRL) {
        int ph = (int)(p->t_ms / 180ULL);
        draw_emote_sparkle(frame, cx - 8, 2 + (ph & 1), ph, 0.92f);
        draw_emote_sparkle(frame, cx + 8, 3 - (ph & 1), ph + 1, 0.92f);
    } else if (p->action == ACT_THINK) {
        draw_emote_think(frame, on_right ? (cx + 6) : (cx - 6), on_right ? 1 : -1, p->t_ms);
    }
}

void render_chibi_pose(MatrixFrame frame, const ChibiPoseParams *p) {
    ChibiPoseParams clamped = *p;
    if (clamped.cx < 5) clamped.cx = 5;
    if (clamped.cx > 19) clamped.cx = 19;
    int top_y = 2 + clamped.dy;

    draw_chibi_shadow(frame, clamped.cx, clamped.dy);
    if (clamped.pose == CHIBI_POSE_BACK) {
        draw_chibi_back(frame, clamped.cx, top_y, clamped.tail_lift);
    } else if (clamped.pose == CHIBI_POSE_WALK) {
        draw_chibi_walk(frame, clamped.cx, top_y, clamped.flip,
                        clamped.eye, clamped.mouth, clamped.tail_lift, clamped.walk_step);
    } else {
        draw_chibi_front(frame, &clamped);
    }
    draw_pose_emote(frame, &clamped, clamped.cx);
}
