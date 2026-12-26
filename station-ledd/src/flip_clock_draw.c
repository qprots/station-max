#include <math.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_flip_clock.h"
#include "ledd_text.h"

static void draw_tiny_stool(MatrixFrame frame) {
    /* Soft floor shadow under stool */
    for (int x = 2; x <= 7; x++) put_px(frame, x, 15, 30);
    /* Wooden seat at y=12 */
    for (int x = 2; x <= 7; x++) put_px(frame, x, 12, (x == 2 || x == 7) ? 105 : 135);
    /* Two sturdy stool legs */
    for (int y = 13; y <= 15; y++) {
        put_px(frame, 3, y, 95);
        put_px(frame, 6, y, 95);
    }
}

static void draw_digit_rows(MatrixFrame frame, int digit, int x0, int y0,
                            int r_start, int r_end, uint8_t val) {
    if (digit < 0 || digit > 9) return;
    const Glyph *g = find_glyph((uint32_t)('0' + digit));
    for (int ry = r_start; ry <= r_end; ry++) {
        if (ry < 0 || ry >= 5) continue;
        uint8_t row = g->rows[ry];
        for (int rx = 0; rx < g->w; rx++) {
            if (row & (1U << (g->w - 1 - rx))) {
                put_px(frame, x0 + rx, y0 + ry, val);
            }
        }
    }
}

static void draw_two_digits_rows(MatrixFrame frame, int val2, int y_top,
                                 int r_start, int r_end, uint8_t br) {
    draw_digit_rows(frame, val2 / 10, 16, y_top + 1, r_start, r_end, br);
    draw_digit_rows(frame, val2 % 10, 20, y_top + 1, r_start, r_end, br);
}

static void draw_flip_card(MatrixFrame frame, int y_top, int old_val,
                           int new_val, float flip_prog) {
    /* Mechanical bezel x=15..23, y=y_top..y_top+6 */
    for (int x = 15; x <= 23; x++) {
        put_px(frame, x, y_top, 50);
        put_px(frame, x, y_top + 6, 40);
    }
    for (int y = y_top + 1; y <= y_top + 5; y++) {
        put_px(frame, 15, y, 45);
        put_px(frame, 23, y, 45);
    }
    /* Side hinge pins */
    put_px(frame, 15, y_top + 3, 95);
    put_px(frame, 23, y_top + 3, 95);

    if (flip_prog < 0.0f) {
        draw_two_digits_rows(frame, new_val, y_top, 0, 4, 255);
    } else if (flip_prog < 0.45f) {
        draw_two_digits_rows(frame, new_val, y_top, 0, 1, 210);
        draw_two_digits_rows(frame, old_val, y_top, 3, 4, 225);
        int fy = (flip_prog < 0.22f) ? (y_top + 2) : (y_top + 3);
        for (int x = 16; x <= 22; x++) put_px(frame, x, fy, 255);
    } else if (flip_prog < 0.65f) {
        draw_two_digits_rows(frame, new_val, y_top, 0, 1, 240);
        draw_two_digits_rows(frame, old_val, y_top, 4, 4, 155);
        for (int x = 16; x <= 22; x++) put_px(frame, x, y_top + 3, 255);
    } else {
        draw_two_digits_rows(frame, new_val, y_top, 0, 4, 255);
        put_px(frame, 15, y_top + 2, 215); /* tiny mechanical click spark */
        for (int x = 16; x <= 22; x++) {
            uint8_t fl = (flip_prog < 0.85f) ? 140 : 85;
            put_px(frame, x, y_top + 5, fl);
        }
    }
}

void flip_clock_render_scene(MatrixFrame frame, const FlipClockState *st,
                             int ss, uint64_t t_ms) {
    draw_tiny_stool(frame);

    /* Breathing seconds tick pip centered between HH and MM cards */
    float phase = (float)(t_ms % 1000ULL) / 1000.0f * 2.0f * PI_F;
    put_px(frame, 19, 8, (uint8_t)(120.0f + 130.0f * (0.5f + 0.5f * cosf(phase))));

    uint64_t el = t_ms - st->phase_start_ms;
    float hh_prog = (st->phase == FLIP_HOUR) ? ((float)el / 700.0f) : -1.0f;
    float mm_prog = (st->phase == FLIP_MIN)  ? ((float)el / 700.0f) : -1.0f;
    if (hh_prog > 1.0f) hh_prog = 1.0f;
    if (mm_prog > 1.0f) mm_prog = 1.0f;

    int show_hh = (st->phase == FLIP_HOUR) ? st->target_hh : st->disp_hh;
    int show_mm = (st->phase == FLIP_MIN)  ? st->target_mm : st->disp_mm;

    draw_flip_card(frame, 1, st->old_hh, show_hh, hh_prog);
    draw_flip_card(frame, 9, st->old_mm, show_mm, mm_prog);

    int cx = (int)lroundf(st->ch_x);
    if (st->phase == FLIP_SIT) {
        draw_flip_chibi_sit(frame, 5, ss, t_ms);
    } else if (st->phase == FLIP_WALK_TO || st->phase == FLIP_WALK_BACK) {
        int step = ((int)floorf(st->walk_phase)) & 3;
        int top_y = (step == 1 || step == 3) ? 1 : 2;
        int flip = (st->phase == FLIP_WALK_BACK) ? 1 : 0;
        for (int sx = cx - 2; sx <= cx + 2; sx++) put_px(frame, sx, 15, 28);
        draw_chibi_walk(frame, cx, top_y, flip, EYE_OPEN, 1, (step & 1), step);
    } else if (st->phase == FLIP_HOUR) {
        draw_flip_chibi_reach(frame, 9, 4, t_ms);
    } else if (st->phase == FLIP_MIN) {
        draw_flip_chibi_reach(frame, 9, 11, t_ms);
    } else {
        draw_flip_chibi_clap(frame, cx, st->celebrate, t_ms);
    }
}
