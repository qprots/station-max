#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_config.h"
#include "ledd_json.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_text.h"
#include "ledd_util.h"

int apply_weather_and_night_controls(const char *body, uint64_t t_ms) {
    int bval = 0, ival = 0, need_bl = 0, wtouched = 0;

    pthread_mutex_lock(&g_state.mtx);
    if (json_get_bool(body, "nightMode", &bval)) {
        if (g_state.night_mode != (bval ? 1 : 0)) {
            g_state.night_mode = bval ? 1 : 0;
            need_bl = 1;
        }
        log_msg("api nightMode -> %d", g_state.night_mode);
    }
    if (json_get_bool(body, "nightMatrixOff", &bval)) {
        if (g_state.night_matrix_off != (bval ? 1 : 0)) {
            g_state.night_matrix_off = bval ? 1 : 0;
            need_bl = 1;
        }
    }
    if (json_get_bool(body, "weatherValid", &bval)) {
        g_state.weather_valid = bval ? 1 : 0;
        wtouched = 1;
    }
    if (json_get_int(body, "weatherTemp", &ival)) {
        g_state.weather_temp = ival;
        wtouched = 1;
    }
    if (json_get_int(body, "weatherCode", &ival)) {
        g_state.weather_code = ival;
        wtouched = 1;
    }
    if (json_get_bool(body, "weatherIsDay", &bval)) {
        g_state.weather_is_day = bval ? 1 : 0;
        wtouched = 1;
    }
    if (json_get_bool(body, "weatherAutoPeek", &bval)) {
        g_state.weather_auto_peek = bval ? 1 : 0;
        wtouched = 1;
    }
    if (json_get_bool(body, "weatherPeek", &bval) && bval) {
        g_state.weather_peek_until_ms = t_ms + 7000ULL;
        wtouched = 1;
    }
    int wv = g_state.weather_valid, wt = g_state.weather_temp, wc = g_state.weather_code;
    pthread_mutex_unlock(&g_state.mtx);

    if (wtouched) {
        log_msg("api weather -> valid=%d temp=%d code=%d", wv, wt, wc);
    }
    return need_bl;
}

static void draw_cloud(MatrixFrame f, int ox, int oy, uint8_t b) {
    put_px(f, ox + 2, oy, b); put_px(f, ox + 3, oy, b); put_px(f, ox + 4, oy, b);
    put_px(f, ox + 1, oy + 1, b); put_px(f, ox + 2, oy + 1, b); put_px(f, ox + 3, oy + 1, b);
    put_px(f, ox + 4, oy + 1, b); put_px(f, ox + 5, oy + 1, b);
    for (int x = 0; x <= 6; x++) put_px(f, ox + x, oy + 2, b);
    for (int x = 1; x <= 6; x++) put_px(f, ox + x, oy + 3, (uint8_t)(b * 4 / 5));
}

static void draw_sun(MatrixFrame f, int cx, int cy, uint64_t t_ms) {
    float p = 0.78f + 0.22f * sinf((float)t_ms * 0.005f);
    uint8_t core = (uint8_t)(255.0f * p);
    for (int dy = -1; dy <= 1; dy++) {
        for (int dx = -1; dx <= 1; dx++) {
            put_px(f, cx + dx, cy + dy, core);
        }
    }
    int phase = (int)((t_ms / 420ULL) % 2ULL);
    uint8_t ray = (uint8_t)(190.0f * p);
    if (phase == 0) {
        put_px(f, cx, cy - 3, ray); put_px(f, cx, cy + 3, ray);
        put_px(f, cx - 3, cy, ray); put_px(f, cx + 3, cy, ray);
    } else {
        put_px(f, cx - 2, cy - 2, ray); put_px(f, cx + 2, cy - 2, ray);
        put_px(f, cx - 2, cy + 2, ray); put_px(f, cx + 2, cy + 2, ray);
    }
}

static void draw_moon(MatrixFrame f, uint64_t t_ms) {
    static const int8_t pts[][2] = {
        {4,3},{3,3},{2,4},{2,5},{2,6},{2,7},{3,8},{4,8},{5,8},{3,4},{3,7},{4,7}
    };
    for (size_t i = 0; i < sizeof(pts) / sizeof(pts[0]); i++) {
        put_px(f, pts[i][0], pts[i][1], 230);
    }
    float tw1 = 0.35f + 0.65f * fabsf(sinf((float)t_ms * 0.003f));
    float tw2 = 0.35f + 0.65f * fabsf(cosf((float)t_ms * 0.004f));
    put_px(f, 7, 3, (uint8_t)(220.0f * tw1));
    put_px(f, 8, 6, (uint8_t)(190.0f * tw2));
    put_px(f, 6, 10, (uint8_t)(180.0f * tw1));
}

void render_weather_matrix(MatrixFrame frame, int temp, int wmo_code,
                           int is_day, uint64_t t_ms) {
    if (wmo_code <= 1) {
        if (is_day) draw_sun(frame, 4, 7, t_ms);
        else draw_moon(frame, t_ms);
    } else if (wmo_code == 2) {
        if (is_day) draw_sun(frame, 3, 4, t_ms);
        draw_cloud(frame, 1, 6, 225);
    } else if ((wmo_code >= 51 && wmo_code <= 67) || (wmo_code >= 80 && wmo_code <= 82)) {
        draw_cloud(frame, 1, 3, 210);
        int drop = (int)((t_ms / 180ULL) % 5ULL);
        for (int r = 0; r < 3; r++) {
            int dx = 2 + r * 2;
            int dy = 8 + ((drop + r * 2) % 5);
            put_px(frame, dx, dy, 240);
            put_px(frame, dx, dy + 1, 120);
        }
    } else if ((wmo_code >= 71 && wmo_code <= 77) || wmo_code == 85 || wmo_code == 86) {
        draw_cloud(frame, 1, 3, 215);
        int fl = (int)((t_ms / 280ULL) % 5ULL);
        for (int r = 0; r < 3; r++) {
            int dx = 2 + r * 2 + ((fl + r) % 2);
            int dy = 8 + ((fl + r * 2) % 5);
            put_px(frame, dx, dy, 245);
        }
    } else if (wmo_code >= 95) {
        draw_cloud(frame, 1, 3, 195);
        int flash = ((t_ms / 120ULL) % 14ULL) == 0 || ((t_ms / 120ULL) % 14ULL) == 2;
        if (flash) {
            put_px(frame, 5, 7, 255); put_px(frame, 4, 8, 255);
            put_px(frame, 5, 9, 255); put_px(frame, 4, 10, 255);
            put_px(frame, 3, 11, 230);
        }
    } else {
        int drift = ((t_ms / 900ULL) % 2ULL) ? 1 : 0;
        draw_cloud(frame, 1 + drift, 5, 220);
    }

    char txt[16];
    if (temp > 99) temp = 99;
    if (temp < -99) temp = -99;
    snprintf(txt, sizeof(txt), "%d", temp);
    int tw = measure_text_px(txt);
    int tx = 10 + (12 - tw) / 2;
    if (tx < 10) tx = 10;
    draw_text_5px_clipped(frame, txt, tx, 5, 9, 24, 255);
    int dx = tx + tw + 1;
    if (dx + 1 < MATRIX_W) {
        put_px(frame, dx, 4, 220); put_px(frame, dx + 1, 4, 220);
        put_px(frame, dx, 5, 220); put_px(frame, dx + 1, 5, 220);
    }
}

void render_ring_weather(RingFrame rgb, int wmo_code, int is_day, uint64_t t_ms) {
    float r = 120.0f, g = 140.0f, b = 165.0f;
    if (wmo_code <= 1) {
        if (is_day) { r = 240.0f; g = 175.0f; b = 48.0f; }
        else { r = 55.0f; g = 75.0f; b = 185.0f; }
    } else if ((wmo_code >= 51 && wmo_code <= 67) || (wmo_code >= 80 && wmo_code <= 82)) {
        r = 36.0f; g = 125.0f; b = 225.0f;
    } else if ((wmo_code >= 71 && wmo_code <= 77) || wmo_code == 85 || wmo_code == 86) {
        r = 120.0f; g = 215.0f; b = 245.0f;
    } else if (wmo_code >= 95) {
        r = 165.0f; g = 90.0f; b = 235.0f;
    }
    float breath = 0.45f + 0.35f * sinf((float)t_ms * 0.0022f);
    for (int i = 0; i < RING_N; i++) {
        float w = 0.72f + 0.28f * sinf((float)i * 0.52f + (float)t_ms * 0.0018f);
        float k = breath * w;
        rgb[i][0] = (uint8_t)(r * k);
        rgb[i][1] = (uint8_t)(g * k);
        rgb[i][2] = (uint8_t)(b * k);
    }
}
