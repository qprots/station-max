#ifndef LEDD_TEXT_H
#define LEDD_TEXT_H

#include <stdint.h>
#include "ledd_types.h"

void put_px(MatrixFrame frame, int x, int y, uint8_t v);
uint32_t fold_upper(uint32_t cp);
const Glyph *find_glyph(uint32_t cp);
uint32_t utf8_next(const char **p);
int measure_text_px(const char *str);
void draw_text_5px_clipped(MatrixFrame buf, const char *str, int x0, int y0,
                           int min_x, int max_x, uint8_t val);
void draw_small_digit_3x5(MatrixFrame frame, int digit, int x0, int y0, uint8_t val);

#endif /* LEDD_TEXT_H */
