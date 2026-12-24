#include <math.h>
#include "ledd_aquarium.h"
#include "ledd_config.h"
#include "ledd_text.h"
#include "res_aquarium.h"

static AquariumState g_aq = { 0 };

static uint8_t sprite_val(uint8_t code) {
    switch (code) {
        case 1: return 135;
        case 2: return 185;
        case 3: return 75;
        case 4: return 210;
        default: return 0;
    }
}

static void draw_sprite_coded(MatrixFrame frame, int x0, int y0, int w, int h,
                              const uint8_t *cells, int flip) {
    for (int ry = 0; ry < h; ry++) {
        int py = y0 + ry;
        if (py < 1 || py >= MATRIX_H) continue;
        for (int rx = 0; rx < w; rx++) {
            int sx = flip ? (w - 1 - rx) : rx;
            uint8_t code = cells[ry * w + sx];
            if (code == 0) continue;
            int px = x0 + rx;
            if (px < 0 || px >= MATRIX_W) continue;
            uint8_t v = sprite_val(code);
            if (code == 3) {
                frame[py][px] = v;
            } else if (v > frame[py][px]) {
                frame[py][px] = v;
            }
        }
    }
}

static void draw_water_and_seabed(MatrixFrame frame, uint64_t t_ms) {
    float t_s = (float)t_ms / 1000.0f;
    for (int x = 0; x < MATRIX_W; x++) {
        float wave = 0.5f + 0.5f * sinf((float)x * 0.55f - t_s * 1.9f);
        put_px(frame, x, 0, (uint8_t)(22.0f + 28.0f * wave));
        int sy = AQ_SEABED_Y[x];
        for (int y = sy; y < MATRIX_H; y++) {
            uint8_t sand = (uint8_t)(38 + ((x * 7 + y * 5) % 25));
            put_px(frame, x, y, sand);
        }
    }
    /* Tiny swaying anemone / coral tuft at x=17..19, y=13..14 */
    int sway = (int)lroundf(sinf(t_s * 1.5f) * 0.6f);
    put_px(frame, 17, 14, 62);
    put_px(frame, 18, 14, 72);
    put_px(frame, 19, 14, 60);
    put_px(frame, 17 + sway, 13, 55);
    put_px(frame, 19 + sway, 13, 82);
}

static void draw_kelp(MatrixFrame frame, uint64_t t_ms) {
    float t_s = (float)t_ms / 1000.0f;
    for (int k = 0; k < AQ_KELP_COUNT; k++) {
        int bx = AQ_KELP[k].x;
        int h = AQ_KELP[k].height;
        int base_y = AQ_SEABED_Y[bx] - 1;
        for (int r = 0; r < h; r++) {
            float amp = (float)(r + 1) / (float)h;
            int dx = (int)lroundf(sinf(t_s * 1.4f + AQ_KELP[k].phase + (float)r * 0.65f) * 1.15f * amp);
            uint8_t v = (uint8_t)(48 + (r * 40) / ((h > 1) ? (h - 1) : 1));
            put_px(frame, bx + dx, base_y - r, v);
        }
    }
}

static void draw_fauna_and_bubbles(MatrixFrame frame, const AquariumState *st, uint64_t t_ms) {
    /* Visitor: pulsing jellyfish or gliding sea turtle */
    if (st->visitor.kind == AQ_VIS_JELLY) {
        int fr = (int)((t_ms / 340ULL) & 1ULL);
        int vx = (int)lroundf(st->visitor.x);
        int vy = (int)lroundf(st->visitor.y);
        draw_sprite_coded(frame, vx, vy, 3, 4, &AQ_JELLY[fr][0][0], 0);
    } else if (st->visitor.kind == AQ_VIS_TURTLE) {
        int fr = (int)((t_ms / 300ULL) & 1ULL);
        int vx = (int)lroundf(st->visitor.x);
        int vy = (int)lroundf(st->visitor.y);
        draw_sprite_coded(frame, vx, vy, 5, 3, &AQ_TURTLE[fr][0][0], st->visitor.dir < 0);
    }

    /* Fish */
    for (int i = 0; i < AQ_FISH_COUNT; i++) {
        const AqFish *f = &st->fish[i];
        int fr = (int)(((t_ms / (f->plump ? 220ULL : 170ULL)) + (uint64_t)i) & 1ULL);
        int fx = (int)lroundf(f->x);
        int fy = (int)lroundf(f->base_y + f->amp_y * sinf(f->bob_phase));
        if (f->plump) {
            draw_sprite_coded(frame, fx, fy, 5, 3, &AQ_FISH_PLUMP[fr][0][0], f->dir < 0);
        } else {
            draw_sprite_coded(frame, fx, fy, 4, 3, &AQ_FISH_MINNOW[fr][0][0], f->dir < 0);
        }
    }

    /* Seabed crab */
    int cfr = (st->crab.pause_s > 0.0f)
        ? (int)((t_ms / 260ULL) & 1ULL)
        : (int)((t_ms / 180ULL) & 1ULL);
    int cx = (int)lroundf(st->crab.x);
    draw_sprite_coded(frame, cx, 12, 5, 3, &AQ_CRAB[cfr][0][0], 0);

    /* Rising bubbles */
    for (int i = 0; i < AQ_BUBBLE_COUNT; i++) {
        const AqBubble *b = &st->bubbles[i];
        if (!b->active) continue;
        int bx = (int)lroundf(b->x + 0.45f * sinf(b->wobble_phase));
        int by = (int)lroundf(b->y);
        if (by >= 1 && by < MATRIX_H - 1) {
            uint8_t bv = (uint8_t)(115 + ((i * 19 + (int)(t_ms / 220ULL)) % 51));
            put_px(frame, bx, by, bv);
        }
    }
}

static void dim_halo_px(MatrixFrame frame, int cx, int cy) {
    for (int dy = -1; dy <= 1; dy++) {
        int py = cy + dy;
        if (py < 0 || py >= MATRIX_H) continue;
        for (int dx = -1; dx <= 1; dx++) {
            int px = cx + dx;
            if (px < 0 || px >= MATRIX_W) continue;
            frame[py][px] = (uint8_t)(frame[py][px] / 4);
        }
    }
}

static void draw_swimming_clock(MatrixFrame frame, int hh, int mm, uint64_t t_ms) {
    float t_s = (float)t_ms / 1000.0f;
    int bx = (int)lroundf(4.0f + 3.0f * sinf(t_s * 0.23f));
    int by = (int)lroundf(5.0f + 2.5f * sinf(t_s * 0.37f + 0.7f));
    if (bx < 1) bx = 1;
    if (bx > 7) bx = 7;
    if (by < 2) by = 2;
    if (by > 8) by = 8;

    int xs[5] = { bx, bx + 4, bx + 8, bx + 10, bx + 14 };
    int chars[5] = { '0' + hh / 10, '0' + hh % 10, ':', '0' + mm / 10, '0' + mm % 10 };
    int ys[5];
    for (int i = 0; i < 5; i++) {
        ys[i] = by + (int)lroundf(sinf(t_s * 1.15f + (float)i * 0.85f) * 0.72f);
    }

    /* Pass 1: soft water-halo knockout behind every lit digit/colon pixel */
    for (int i = 0; i < 5; i++) {
        const Glyph *g = find_glyph((uint32_t)chars[i]);
        for (int ry = 0; ry < 5; ry++) {
            uint8_t row = g->rows[ry];
            for (int rx = 0; rx < g->w; rx++) {
                if (row & (1U << (g->w - 1 - rx))) {
                    dim_halo_px(frame, xs[i] + rx, ys[i] + ry);
                }
            }
        }
    }

    /* Pass 2: crisp bright digits + gently breathing colon */
    float cphase = (float)(t_ms % 2000ULL) / 2000.0f * 2.0f * PI_F;
    uint8_t cval = (uint8_t)(192.0f + 62.0f * cosf(cphase));
    for (int i = 0; i < 5; i++) {
        if (i == 2) {
            put_px(frame, xs[i], ys[i] + 1, cval);
            put_px(frame, xs[i], ys[i] + 3, cval);
        } else {
            draw_small_digit_3x5(frame, chars[i] - '0', xs[i], ys[i], 255);
        }
    }
}

void aquarium_render_scene(MatrixFrame frame, const AquariumState *st,
                           int hh, int mm, uint64_t t_ms) {
    draw_water_and_seabed(frame, t_ms);
    draw_kelp(frame, t_ms);
    draw_fauna_and_bubbles(frame, st, t_ms);
    draw_swimming_clock(frame, hh, mm, t_ms);
}

void render_aquarium_clock(MatrixFrame frame, int hh, int mm, uint64_t t_ms) {
    aquarium_step(&g_aq, t_ms);
    aquarium_render_scene(frame, &g_aq, hh, mm, t_ms);
}
