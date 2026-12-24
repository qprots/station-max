#include <math.h>
#include <stdio.h>
#include "ledd_config.h"
#include "ledd_render.h"
#include "ledd_text.h"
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

void render_visualizer(MatrixFrame frame, const char *track, int hh, int mm,
                       const float bands[MATRIX_W], const float peaks[MATRIX_W], uint64_t t_ms) {
    char scroll_str[280];
    if (track && track[0]) {
        snprintf(scroll_str, sizeof(scroll_str), "%s   ", track);
    } else {
        snprintf(scroll_str, sizeof(scroll_str), "\xE2\x99\xAA MUSIC   ");
    }

    int msg_px = measure_text_px(scroll_str);
    if (msg_px <= 0) msg_px = 1;
    int scroll = (int)((t_ms / 90ULL) % (uint64_t)msg_px);
    draw_text_5px_clipped(frame, scroll_str, -scroll, 0, 0, 6, 255);
    if (-scroll + msg_px <= 6) {
        draw_text_5px_clipped(frame, scroll_str, -scroll + msg_px, 0, 0, 6, 255);
    }

    float dot_phase = (float)(t_ms % 1000ULL) / 1000.0f * 2.0f * PI_F;
    frame[2][8] = (uint8_t)(192.0f + 62.0f * cosf(dot_phase));

    char h_str[3], m_str[3];
    snprintf(h_str, sizeof(h_str), "%02d", hh);
    snprintf(m_str, sizeof(m_str), "%02d", mm);
    draw_text_5px_clipped(frame, h_str, 10, 0, 10, 16, 255);
    draw_text_5px_clipped(frame, m_str, 18, 0, 18, 24, 125);

    for (int x = 0; x < MATRIX_W; x++) {
        float bv = isfinite(bands[x]) ? bands[x] : 0.0f;
        float pv = isfinite(peaks[x]) ? peaks[x] : 0.0f;
        if (bv < 0.0f) bv = 0.0f;
        if (pv < 0.0f) pv = 0.0f;
        float h = bv * 10.0f;
        int full = (int)floorf(h);
        float frac = h - (float)full;
        if (full < 0) full = 0;
        if (full > 10) {
            full = 10;
            frac = 0.0f;
        }
        for (int row = 0; row < full; row++) {
            frame[15 - row][x] = (uint8_t)(100 + (row * 135) / 9);
        }
        if (full < 10 && frac > 0.08f) {
            uint8_t v = (uint8_t)(frac * 220.0f);
            if (v > frame[15 - full][x]) frame[15 - full][x] = v;
        }
        int pk = (int)roundf(pv * 9.0f);
        if (pk > 0) {
            if (pk > 9) pk = 9;
            frame[15 - pk][x] = 255;
        }
    }
}
