#include "ledd_chibi.h"
#include "ledd_flip_clock.h"
#include "ledd_text.h"

static void draw_side_head(MatrixFrame frame, int cx, int top_y, ChibiEye eye_mode,
                           int mouth_happy, int tail_lift) {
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
    } else {
        put_chibi_px(frame, cx, top_y, -1, 4, 0, 255);
        put_chibi_px(frame, cx, top_y, -1, 5, 0, 225);
        put_chibi_px(frame, cx, top_y,  2, 4, 0, 255);
        put_chibi_px(frame, cx, top_y,  2, 5, 0, 225);
    }

    put_chibi_px(frame, cx, top_y, -2, 6, 0, 115);
    put_chibi_px(frame, cx, top_y,  3, 6, 0, 110);
    put_chibi_px(frame, cx, top_y,  1, 6, 0, mouth_happy ? 245 : 175);
    put_chibi_px(frame, cx, top_y, -1, 7, 0, 95);
    put_chibi_px(frame, cx, top_y,  0, 7, 0, 105);
    put_chibi_px(frame, cx, top_y,  1, 7, 0, 95);
}

void draw_flip_chibi_sit(MatrixFrame frame, int cx, int ss, uint64_t t_ms) {
    int breath = (int)((t_ms / 950ULL) & 1ULL);
    int top_y = 1 + breath;
    int blink = ((t_ms % 3400ULL) < 140ULL);
    int eager = (ss >= 58);
    ChibiEye eye = blink ? EYE_BLINK : (eager ? EYE_HAPPY : EYE_OPEN);

    draw_side_head(frame, cx, top_y, eye, eager, eager);

    /* Seated dress resting neatly on stool seat (y=12) */
    for (int lx = -1; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 8, 0, (lx == 0 || lx == 1) ? 230 : 200);
    }
    int seat_top = 10;
    for (int lx = -2; lx <= 2; lx++) {
        put_px(frame, cx + lx, seat_top, 220);
        put_px(frame, cx + lx, seat_top + 1, 240);
    }
    /* Cute little hands resting on knees / lap */
    put_px(frame, cx + 2, 10, 255);
    put_px(frame, cx - 2, 10, 195);

    /* Alternating gentle dangling leg kick between stool legs (x=4,5) */
    int kick = (int)((t_ms / 480ULL) & 1ULL);
    put_px(frame, cx - 1, 13, 210);
    put_px(frame, cx,     13, 210);
    if (kick) {
        put_px(frame, cx - 1, 14, 220);
        put_px(frame, cx,     13, 245);
    } else {
        put_px(frame, cx,     14, 220);
        put_px(frame, cx - 1, 13, 245);
    }
}

void draw_flip_chibi_reach(MatrixFrame frame, int cx, int reach_y, uint64_t t_ms) {
    int hop = (int)((t_ms / 240ULL) & 1ULL);
    int top_y = (reach_y <= 5) ? 0 : (1 + hop);

    draw_side_head(frame, cx, top_y, EYE_OPEN, 1, (reach_y <= 5));

    for (int lx = -1; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 8, 0, (lx == 0 || lx == 1) ? 230 : 205);
    }
    for (int lx = -2; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 9, 0, (lx == 0) ? 235 : 215);
    }
    for (int lx = -3; lx <= 2; lx++) {
        put_chibi_px(frame, cx, top_y, lx, 10, 0, (lx == 0) ? 255 : 230);
    }

    /* Planted feet */
    put_px(frame, cx - 1, 13, 200);
    put_px(frame, cx + 1, 13, 210);
    put_px(frame, cx - 1, 14, 215);
    put_px(frame, cx + 2, 14, 225);

    /* Reaching arm + hand onto the flip-clock card edge (x=15) */
    int sy = (reach_y <= 5) ? (top_y + 7) : (top_y + 8);
    for (int x = cx + 2; x <= 14; x++) {
        int frac = (x - (cx + 2));
        int span = (14 - (cx + 2));
        int y = (span > 0) ? (sy + ((reach_y - sy) * frac) / span) : reach_y;
        put_px(frame, x, y, 220);
    }
    put_px(frame, 14, reach_y, 255);
}

void draw_flip_chibi_clap(MatrixFrame frame, int cx, int celebrate_lvl, uint64_t t_ms) {
    int beat = (int)((t_ms / 180ULL) % 2ULL);
    int dy = beat ? 0 : 1;
    ChibiPoseParams p = {
        cx, dy, CHIBI_POSE_FRONT, 0, ACT_IDLE, EYE_HAPPY, 0, 3, 1,
        !beat, 0, 0, 0, t_ms, 0.5f
    };
    draw_chibi_front(frame, &p);

    /* Animated clapping hands in front of dress */
    int hy = 9 + dy;
    if (beat) {
        /* Clapped together with a bright spark right between palms */
        put_px(frame, cx - 1, hy, 255);
        put_px(frame, cx,     hy, 255);
        put_px(frame, cx + 1, hy, 255);
        put_px(frame, cx, hy - 1, 180);
    } else {
        /* Hands open wide ready for next clap */
        put_px(frame, cx - 4, hy - 1, 240);
        put_px(frame, cx + 4, hy - 1, 240);
    }

    int sph = (int)(t_ms / 160ULL);
    if (celebrate_lvl >= 2) {
        int hy_off = ((t_ms / 240ULL) & 1ULL) ? 0 : 1;
        draw_emote_heart(frame, 0, hy_off, 0.95f);
    } else {
        draw_emote_sparkle(frame, 1, 3, sph, 0.9f);
    }
    draw_emote_sparkle(frame, 12, 2, sph + 1, 0.95f);
}
