#include "ledd_chibi.h"
#include "ledd_text.h"

void draw_chibi_slip(MatrixFrame frame, int cx, uint64_t t_ms) {
    int top_y = 0;
    uint8_t pop = ((t_ms / 90ULL) & 1ULL) ? 255 : 190;
    put_px(frame, cx + 4, 0, pop);
    put_px(frame, cx + 4, 1, pop);
    put_px(frame, cx + 4, 3, pop);

    for (int lx = -2; lx <= 1; lx++) put_px(frame, cx + lx - 1, top_y + 1, 220);
    for (int lx = -3; lx <= 2; lx++) put_px(frame, cx + lx - 1, top_y + 2, 185);
    put_px(frame, cx - 4, top_y + 3, 255);
    put_px(frame, cx - 5, top_y + 4, 135);
    put_px(frame, cx - 3, top_y + 3, 140);
    put_px(frame, cx + 2, top_y + 3, 125);
    put_px(frame, cx - 4, top_y + 5, 115);
    put_px(frame, cx + 2, top_y + 5, 110);

    put_px(frame, cx - 2, top_y + 4, 255);
    put_px(frame, cx - 2, top_y + 5, 225);
    put_px(frame, cx + 1, top_y + 4, 255);
    put_px(frame, cx + 1, top_y + 5, 225);
    put_px(frame, cx,     top_y + 6, 255);

    put_px(frame, cx - 4, top_y + 7, 210);
    put_px(frame, cx - 3, top_y + 8, 200);
    put_px(frame, cx + 3, top_y + 6, 215);
    put_px(frame, cx + 4, top_y + 5, 230);

    for (int lx = -2; lx <= 1; lx++) put_px(frame, cx + lx, top_y + 8, 225);
    for (int lx = -2; lx <= 2; lx++) put_px(frame, cx + lx, top_y + 9, 235);
    for (int lx = -2; lx <= 3; lx++) put_px(frame, cx + lx, top_y + 10, 240);

    put_px(frame, cx + 2, top_y + 11, 200);
    put_px(frame, cx + 4, top_y + 10, 220);
    put_px(frame, cx + 3, top_y + 12, 195);
    put_px(frame, cx + 5, top_y + 11, 215);

    for (int sx = cx - 2; sx <= cx + 3; sx++) put_px(frame, sx, 13, 28);
}

static void draw_flop_head(MatrixFrame frame, int by, int st) {
    put_px(frame, 0, by + 3, 145);
    put_px(frame, 0, by + 4, 125);
    put_px(frame, 1, by + 2, 255);
    put_px(frame, 1, by + 3, 150);
    put_px(frame, 1, by + 4, 135);

    put_px(frame, 3, by,     195);
    put_px(frame, 4, by,     230);
    put_px(frame, 5, by,     195);
    for (int x = 2; x <= 6; x++) put_px(frame, x, by + 1, (x == 4) ? 225 : 175);
    put_px(frame, 2, by + 2, 165);
    put_px(frame, 7, by + 2, 135);
    put_px(frame, 2, by + 3, 155);
    put_px(frame, 7, by + 3, 125);
    put_px(frame, 2, by + 4, 130);
    put_px(frame, 3, by + 5, 115);
    put_px(frame, 6, by + 5, 115);

    if ((st & 1) == 0) {
        put_px(frame, 3, by + 2, 255);
        put_px(frame, 4, by + 3, 255);
        put_px(frame, 6, by + 2, 255);
        put_px(frame, 5, by + 3, 255);
    } else {
        put_px(frame, 3, by + 3, 240);
        put_px(frame, 4, by + 2, 240);
        put_px(frame, 5, by + 2, 240);
        put_px(frame, 6, by + 3, 240);
    }
    put_px(frame, 3, by + 4, 80);
    put_px(frame, 6, by + 4, 80);
    put_px(frame, 4, by + 4, 215);
}

void draw_chibi_flop(MatrixFrame frame, uint64_t t_ms, uint64_t flop_el_ms) {
    int kick = (int)((t_ms / 130ULL) % 2ULL);
    int bounce = (flop_el_ms < 140ULL) ? 1 : 0;
    int by = 6 + bounce;

    for (int sx = 2; sx <= 11; sx++) {
        put_px(frame, sx, 13, (sx >= 4 && sx <= 9) ? 40 : 24);
    }

    int st = (int)((t_ms / 150ULL) % 4ULL);
    put_px(frame, 2 + (st & 1),       3 - (st == 1 ? 1 : 0), (st == 0 || st == 2) ? 255 : 100);
    put_px(frame, 5 + ((st + 1) & 1), 2 + (st == 2 ? 1 : 0), (st == 1 || st == 3) ? 255 : 110);
    put_px(frame, 8 - (st & 1),       4 - (st == 0 ? 1 : 0), (st == 0 || st == 3) ? 225 : 85);

    draw_flop_head(frame, by, st);

    for (int x = 7; x <= 9; x++) {
        put_px(frame, x, by + 3, 200);
        put_px(frame, x, by + 4, 235);
        put_px(frame, x, by + 5, 245);
    }
    put_px(frame, 10, by + 4, 210);
    put_px(frame, 10, by + 5, 225);
    put_px(frame, 7, by + 2, 210);

    int f1y = kick ? (by + 3) : (by + 5);
    int f2y = kick ? (by + 5) : (by + 3);
    if (f1y > 12) f1y = 12;
    if (f2y > 12) f2y = 12;
    put_px(frame, 11, f1y, 215);
    put_px(frame, 12, f1y, 225);
    put_px(frame, 11, f2y, 185);
}
