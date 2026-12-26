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
    if (json_get_bool(body, "weatherPeriodic", &bval)) {
        g_state.weather_periodic = bval ? 1 : 0;
        g_state.weather_period_anchor_ms = t_ms;
        write_cfg_int(CFG_WEATHER_PERIODIC_PATH, g_state.weather_periodic);
        log_msg("api weatherPeriodic -> %d", g_state.weather_periodic);
    }
    if (json_get_int(body, "weatherPeriodSec", &ival)) {
        if (ival < 10) ival = 10;
        if (ival > 3600) ival = 3600;
        g_state.weather_period_sec = ival;
        g_state.weather_period_anchor_ms = t_ms;
        write_cfg_int(CFG_WEATHER_PERIOD_PATH, ival);
        log_msg("api weatherPeriodSec -> %d", ival);
    }
    if (json_get_int(body, "weatherDurationSec", &ival)) {
        if (ival < 1) ival = 1;
        if (ival > 3600) ival = 3600;
        g_state.weather_duration_sec = ival;
        g_state.weather_period_anchor_ms = t_ms;
        write_cfg_int(CFG_WEATHER_DURATION_PATH, ival);
        log_msg("api weatherDurationSec -> %d", ival);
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
    static const uint16_t rows[5] = { 0x038, 0x0FC, 0x1FF, 0x1FF, 0x0FE };
    for (int ry = 0; ry < 5; ry++) {
        uint8_t v = b;
        if (ry == 0) v = (b > 235) ? 255 : (uint8_t)(b + 20);
        else if (ry == 4) v = (uint8_t)((b * 78) / 100);
        for (int rx = 0; rx < 9; rx++) {
            if (rows[ry] & (1u << (8 - rx))) put_px(f, ox + rx, oy + ry, v);
        }
    }
}

static void draw_sun(MatrixFrame f, int cx, int cy, int radius, uint64_t t_ms) {
    float pulse = 0.80f + 0.20f * sinf((float)t_ms * 0.006f);
    uint8_t core = (uint8_t)(205.0f + 50.0f * pulse);
    for (int dy = -1; dy <= 1; dy++) {
        for (int dx = -1; dx <= 1; dx++) {
            put_px(f, cx + dx, cy + dy, core);
        }
    }
    static const int8_t dirs[8][2] = {
        {0,-1}, {1,-1}, {1,0}, {1,1}, {0,1}, {-1,1}, {-1,0}, {-1,-1}
    };
    for (int k = 0; k < 8; k++) {
        int dx = dirs[k][0];
        int dy = dirs[k][1];
        int max_s = (k % 2 == 0) ? radius : (radius - 1);
        float wave = 0.55f + 0.45f * sinf((float)t_ms * 0.0052f - (float)k * 0.85f);
        uint8_t v = (uint8_t)(115.0f + 140.0f * wave);
        for (int s = 2; s <= max_s; s++) {
            uint8_t pv = (s == max_s && k % 2 == 0) ? 255 : v;
            put_px(f, cx + dx * s, cy + dy * s, pv);
        }
    }
}

static void draw_moon(MatrixFrame f, uint64_t t_ms) {
    int bob = (int)lroundf(sinf((float)t_ms * 0.0015f));
    int cx = 4;
    int cy = 6 + bob;
    float pulse = 0.82f + 0.18f * sinf((float)t_ms * 0.0042f);
    uint8_t mv = (uint8_t)(205.0f + 50.0f * pulse);
    for (int y = cy - 5; y <= cy + 5; y++) {
        for (int x = cx - 5; x <= cx + 5; x++) {
            float dx = (float)(x - cx);
            float dy = (float)(y - cy);
            float dx2 = (float)(x - cx - 2);
            float dy2 = (float)(y - cy + 1);
            float d1 = sqrtf(dx * dx + dy * dy);
            float d2 = sqrtf(dx2 * dx2 + dy2 * dy2);
            if (d1 <= 4.1f && d2 >= 3.7f) {
                uint8_t v = mv;
                if (d1 > 3.4f) v = (uint8_t)((mv * 75) / 100);
                put_px(f, x, y, v);
            }
        }
    }
    static const int8_t stars[][3] = {
        {1,1,0}, {4,0,2}, {8,1,4}, {12,1,6}, {15,0,1}, {19,2,3}, {22,0,5},
        {23,4,2}, {1,12,4}, {4,14,1}, {8,11,5}, {12,14,3}, {16,12,0},
        {20,14,4}, {23,11,6}, {0,8,3}, {9,3,1}
    };
    for (size_t i = 0; i < sizeof(stars) / sizeof(stars[0]); i++) {
        float tw = 0.5f + 0.5f * sinf((float)t_ms * 0.0045f + (float)stars[i][2] * 0.8f);
        uint8_t v = (uint8_t)(75.0f + 175.0f * tw);
        int sx = stars[i][0], sy = stars[i][1];
        put_px(f, sx, sy, v);
        if (i % 3 == 0) {
            uint8_t av = (uint8_t)(v / 2);
            put_px(f, sx - 1, sy, av);
            put_px(f, sx + 1, sy, av);
            put_px(f, sx, sy - 1, av);
            put_px(f, sx, sy + 1, av);
        }
    }
}

static void draw_rain(MatrixFrame f, uint64_t t_ms, int heavy) {
    int count = heavy ? 18 : 9;
    int speed = heavy ? 68 : 105;
    int fall = (int)((t_ms / (uint64_t)speed) % 100000ULL);
    for (int i = 0; i < count; i++) {
        int x0 = (i * 7 + 3) % MATRIX_W;
        int phase = (i * 11 + 5) % (heavy ? 10 : 8);
        int y = 6 + ((phase + fall + (i % 3)) % (heavy ? 10 : 9));
        int x = x0 - (y - 6) / 4;
        while (x < 0) x += MATRIX_W;
        while (x >= MATRIX_W) x -= MATRIX_W;
        uint8_t v = (uint8_t)(170 + (i * 37) % 70);
        put_px(f, x, y, v);
        if (heavy && y > 6) {
            put_px(f, x + 1, y - 1, (uint8_t)((v * 65) / 100));
        } else if (!heavy) {
            put_px(f, x, y + 1, (uint8_t)((v * 45) / 100));
        }
    }
}

static void draw_snow(MatrixFrame f, uint64_t t_ms) {
    int fall = (int)((t_ms / 140ULL) % 100000ULL);
    for (int i = 0; i < 16; i++) {
        int x0 = (i * 9 + 2) % MATRIX_W;
        int phase = (i * 13 + 4) % 12;
        int y = 4 + ((phase + fall + (i & 1)) % 12);
        float sway = 1.35f * sinf((float)t_ms * 0.0024f + (float)i * 1.7f);
        int x = (x0 + (int)lroundf(sway) + MATRIX_W) % MATRIX_W;
        float tw = 0.65f + 0.35f * sinf((float)t_ms * 0.005f + (float)i);
        uint8_t v = (uint8_t)(170.0f + 85.0f * tw);
        put_px(f, x, y, v);
        if ((i & 3) == 0) {
            uint8_t av = (uint8_t)((v * 60) / 100);
            put_px(f, (x + MATRIX_W - 1) % MATRIX_W, y, av);
            put_px(f, (x + 1) % MATRIX_W, y, av);
        }
    }
}

static void draw_wind_lines(MatrixFrame f, uint64_t t_ms, uint8_t base) {
    for (int k = 0; k < 3; k++) {
        int y = (k == 0) ? 1 : ((k == 1) ? 12 : 14);
        int shift = (int)((t_ms / (uint64_t)(110 + k * 45)) % MATRIX_W);
        int period = 13 + k;
        for (int x = 0; x < MATRIX_W; x++) {
            int seg = (x + shift + k * 5) % period;
            if (seg < 5) {
                uint8_t v = (seg == 2) ? (uint8_t)(base + 45) : base;
                put_px(f, x, y, v);
            }
        }
    }
}

static void draw_fog(MatrixFrame f, uint64_t t_ms) {
    for (int band = 0; band < 4; band++) {
        int y = (band == 0) ? 1 : ((band == 1) ? 10 : ((band == 2) ? 12 : 14));
        int speed = 55 + band * 28;
        int shift = (int)((t_ms / (uint64_t)speed) % MATRIX_W);
        int period = 6 + band;
        for (int x = 0; x < MATRIX_W; x++) {
            int seg = (x + shift + band * 3) % period;
            if (seg < period - 2) {
                uint8_t v = (uint8_t)(62 + band * 14 + (seg == 0 ? 28 : 0));
                put_px(f, x, y, v);
            }
        }
    }
}

static void draw_lightning(MatrixFrame f, uint64_t t_ms) {
    uint64_t p = t_ms % 3200ULL;
    if (p >= 430ULL) return;
    int flick = ((p / 55ULL) % 2ULL) == 0;
    if (p >= 100ULL && !flick) return;
    static const int8_t bolt[][2] = {
        {6,7}, {5,8}, {6,9}, {5,10}, {7,11}, {6,12}, {7,13}, {6,14}, {5,15}
    };
    for (size_t i = 0; i < sizeof(bolt) / sizeof(bolt[0]); i++) {
        uint8_t v = (i == 0 || i == 4) ? 255 : 225;
        put_px(f, bolt[i][0], bolt[i][1], v);
        if (i % 2 == 0) put_px(f, bolt[i][0] + 1, bolt[i][1], 120);
    }
}

void render_weather_matrix(MatrixFrame frame, int temp, int wmo_code,
                           int is_day, uint64_t t_ms) {
    if (wmo_code <= 1) {
        if (is_day) {
            draw_sun(frame, 4, 6, 4, t_ms);
        } else {
            draw_moon(frame, t_ms);
        }
    } else if (wmo_code == 2) {
        draw_sun(frame, 4, 4, 3, t_ms);
        int drift = (int)lroundf(sinf((float)t_ms * 0.0022f));
        draw_cloud(frame, drift, 5, 235);
    } else if (wmo_code == 45 || wmo_code == 48) {
        draw_cloud(frame, 0, 2 + ((t_ms / 1200ULL) & 1ULL), 205);
        draw_fog(frame, t_ms);
    } else if (wmo_code == 3) {
        int bob = (int)lroundf(sinf((float)t_ms * 0.0018f));
        draw_cloud(frame, 0, 3 + bob, 230);
        draw_wind_lines(frame, t_ms, 72);
    } else if ((wmo_code >= 51 && wmo_code <= 67) || (wmo_code >= 80 && wmo_code <= 82)) {
        draw_cloud(frame, 0, 2 + ((t_ms / 900ULL) & 1ULL), 235);
        draw_rain(frame, t_ms, wmo_code >= 61 && wmo_code <= 67);
    } else if ((wmo_code >= 71 && wmo_code <= 77) || wmo_code == 85 || wmo_code == 86) {
        draw_cloud(frame, 0, 2 + ((t_ms / 1000ULL) & 1ULL), 240);
        draw_snow(frame, t_ms);
    } else if (wmo_code >= 95) {
        draw_cloud(frame, 0, 2, 220);
        draw_rain(frame, t_ms, 1);
        draw_lightning(frame, t_ms);
    } else {
        int drift = (int)lroundf(sinf((float)t_ms * 0.0017f));
        draw_cloud(frame, 0, 3 + drift, 225);
        draw_wind_lines(frame, t_ms, 60);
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
