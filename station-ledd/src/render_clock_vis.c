#include <math.h>
#include "ledd_config.h"
#include "ledd_render.h"
#include "res_digits.h"

void render_clock(MatrixFrame frame, int hh, int mm, uint64_t t_ms) {
    if (hh < 0) hh = 0;
    if (hh > 23) hh = 23;
    if (mm < 0) mm = 0;
    if (mm > 59) mm = 59;
    int d[4] = { hh / 10, hh % 10, mm / 10, mm % 10 };
    int xs[4] = { 0, 6, 14, 20 };
    for (int i = 0; i < 4; i++) {
        for (int ry = 0; ry < 14; ry++) {
            uint8_t row = BIG_DIGITS[d[i]][ry];
            for (int rx = 0; rx < 5; rx++) {
                if (row & (1U << (4 - rx))) {
                    frame[1 + ry][xs[i] + rx] = 255;
                }
            }
        }
    }
    float phase = (float)(t_ms % 2000ULL) / 2000.0f * 2.0f * PI_F;
    uint8_t cval = (uint8_t)(155.0f + 100.0f * cosf(phase));
    frame[4][12] = cval;
    frame[5][12] = cval;
    frame[10][12] = cval;
    frame[11][12] = cval;
}
