#include <stddef.h>
#include "ledd_text.h"
#include "res_font_5px.h"

void put_px(MatrixFrame frame, int x, int y, uint8_t v) {
    if (x >= 0 && x < MATRIX_W && y >= 0 && y < MATRIX_H && v > frame[y][x]) {
        frame[y][x] = v;
    }
}

uint32_t fold_upper(uint32_t cp) {
    if (cp >= 'a' && cp <= 'z') return cp - 32;
    if (cp >= 0x0430 && cp <= 0x044F) return cp - 0x20;
    if (cp == 0x0451) return 0x0401; /* ё -> Ё */
    if (cp == 0x2013 || cp == 0x2014) return '-';
    return cp;
}

const Glyph *find_glyph(uint32_t cp) {
    cp = fold_upper(cp);
    size_t n = sizeof(FONT_5PX) / sizeof(FONT_5PX[0]);
    for (size_t i = 0; i < n; i++) {
        if (FONT_5PX[i].cp == cp) return &FONT_5PX[i];
    }
    return &FONT_5PX[0]; /* space */
}

uint32_t utf8_next(const char **p) {
    const unsigned char *s = (const unsigned char *)*p;
    if (!*s) return 0;
    uint32_t cp;
    if (s[0] < 0x80) {
        cp = s[0];
        *p += 1;
    } else if ((s[0] & 0xE0) == 0xC0 && (s[1] & 0xC0) == 0x80) {
        cp = ((uint32_t)(s[0] & 0x1F) << 6) | (s[1] & 0x3F);
        *p += 2;
    } else if ((s[0] & 0xF0) == 0xE0 && (s[1] & 0xC0) == 0x80 && (s[2] & 0xC0) == 0x80) {
        cp = ((uint32_t)(s[0] & 0x0F) << 12) | ((uint32_t)(s[1] & 0x3F) << 6) | (s[2] & 0x3F);
        *p += 3;
    } else if ((s[0] & 0xF8) == 0xF0 && (s[1] & 0xC0) == 0x80 && (s[2] & 0xC0) == 0x80 && (s[3] & 0xC0) == 0x80) {
        cp = ((uint32_t)(s[0] & 0x07) << 18) | ((uint32_t)(s[1] & 0x3F) << 12) |
             ((uint32_t)(s[2] & 0x3F) << 6) | (s[3] & 0x3F);
        *p += 4;
    } else {
        cp = ' ';
        *p += 1;
    }
    return cp;
}

int measure_text_px(const char *str) {
    if (!str) return 0;
    int px = 0;
    const char *p = str;
    while (*p) {
        uint32_t cp = utf8_next(&p);
        if (!cp) break;
        const Glyph *g = find_glyph(cp);
        px += g->w + 1;
    }
    return px > 0 ? px - 1 : 0;
}

void draw_text_5px_clipped(MatrixFrame buf, const char *str, int x0, int y0,
                           int min_x, int max_x, uint8_t val) {
    if (!str) return;
    int x = x0;
    const char *p = str;
    if (min_x < 0) min_x = 0;
    if (max_x >= MATRIX_W) max_x = MATRIX_W - 1;
    while (*p) {
        uint32_t cp = utf8_next(&p);
        if (!cp) break;
        const Glyph *g = find_glyph(cp);
        if (x + g->w > min_x && x <= max_x) {
            for (int ry = 0; ry < 5; ry++) {
                int py = y0 + ry;
                if (py < 0 || py >= MATRIX_H) continue;
                uint8_t row = g->rows[ry];
                for (int rx = 0; rx < g->w; rx++) {
                    if (row & (1U << (g->w - 1 - rx))) {
                        int px = x + rx;
                        if (px >= min_x && px <= max_x && val > buf[py][px]) {
                            buf[py][px] = val;
                        }
                    }
                }
            }
        }
        x += g->w + 1;
    }
}

void draw_small_digit_3x5(MatrixFrame frame, int digit, int x0, int y0, uint8_t val) {
    if (digit < 0 || digit > 9) return;
    const Glyph *g = find_glyph((uint32_t)('0' + digit));
    for (int ry = 0; ry < 5; ry++) {
        uint8_t row = g->rows[ry];
        for (int rx = 0; rx < g->w; rx++) {
            if (row & (1U << (g->w - 1 - rx))) {
                put_px(frame, x0 + rx, y0 + ry, val);
            }
        }
    }
}
