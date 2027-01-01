#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_config.h"
#include "ledd_json.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_text.h"
#include "ledd_util.h"

static int hex_nibble(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static int parse_rgb_hex(const char *hex, uint8_t rgb[3]) {
    const char *p = (hex && hex[0] == '#') ? hex + 1 : hex;
    if (!p || strlen(p) < 6) return 0;
    unsigned r = 0, g = 0, b = 0;
    if (sscanf(p, "%02x%02x%02x", &r, &g, &b) != 3) return 0;
    rgb[0] = (uint8_t)r;
    rgb[1] = (uint8_t)g;
    rgb[2] = (uint8_t)b;
    return 1;
}

void apply_notify_and_canvas_controls(const char *body, uint64_t t_ms) {
    char text[128];
    int ival = 0, bval = 0;

    if (json_get_str(body, "notifyText", text, sizeof(text)) ||
        json_get_str(body, "notify", text, sizeof(text))) {
        if (text[0]) {
            int dur = 7000;
            if (json_get_int(body, "notifyMs", &ival)) {
                dur = (ival < 1500) ? 1500 : ((ival > 30000) ? 30000 : ival);
            }
            pthread_mutex_lock(&g_state.mtx);
            snprintf(g_state.notify_text, sizeof(g_state.notify_text), "%s", text);
            g_state.notify_start_ms = t_ms;
            g_state.notify_until_ms = t_ms + (uint64_t)dur;
            pthread_mutex_unlock(&g_state.mtx);
            log_msg("api notify -> '%s' (%dms)", text, dur);
        }
    }

    if (json_get_bool(body, "canvasClear", &bval) && bval) {
        pthread_mutex_lock(&g_state.mtx);
        memset(g_state.canvas_grid, 0, sizeof(g_state.canvas_grid));
        g_state.canvas_until_ms = 0;
        pthread_mutex_unlock(&g_state.mtx);
    }

    char grid[MATRIX_W * MATRIX_H + 16];
    if (json_get_str(body, "canvasGrid", grid, sizeof(grid))) {
        size_t len = strlen(grid);
        int sec = 60;
        if (json_get_int(body, "canvasSec", &ival)) {
            sec = (ival < 0) ? 0 : ((ival > 3600) ? 3600 : ival);
        }
        pthread_mutex_lock(&g_state.mtx);
        if (sec == 0 || len < (size_t)(MATRIX_W * MATRIX_H)) {
            g_state.canvas_until_ms = 0;
        } else {
            for (int y = 0; y < MATRIX_H; y++) {
                for (int x = 0; x < MATRIX_W; x++) {
                    int n = hex_nibble(grid[y * MATRIX_W + x]);
                    g_state.canvas_grid[y][x] = (n > 0) ? (uint8_t)(n * 17) : 0;
                }
            }
            g_state.canvas_until_ms = t_ms + (uint64_t)sec * 1000ULL;
            log_msg("api canvas -> %ds", sec);
        }
        pthread_mutex_unlock(&g_state.mtx);
    }

    char hex[16];
    if (json_get_str(body, "ringFlash", hex, sizeof(hex))) {
        uint8_t rgb[3];
        if (parse_rgb_hex(hex, rgb)) {
            int dur = 4000;
            if (json_get_int(body, "ringFlashMs", &ival)) {
                dur = (ival < 500) ? 500 : ((ival > 20000) ? 20000 : ival);
            }
            pthread_mutex_lock(&g_state.mtx);
            g_state.ring_flash_rgb[0] = rgb[0];
            g_state.ring_flash_rgb[1] = rgb[1];
            g_state.ring_flash_rgb[2] = rgb[2];
            g_state.ring_flash_until_ms = t_ms + (uint64_t)dur;
            pthread_mutex_unlock(&g_state.mtx);
        }
    }

    if (json_get_int(body, "sunrisePct", &ival)) {
        if (ival < 0) ival = 0;
        if (ival > 100) ival = 100;
        pthread_mutex_lock(&g_state.mtx);
        g_state.sunrise_pct = ival;
        pthread_mutex_unlock(&g_state.mtx);
    }
}

void render_notify_or_canvas_matrix(MatrixFrame frame, const RenderSnapshot *s, uint64_t t_ms) {
    if (s->notify_show && s->notify_text[0]) {
        int tw = measure_text_px(s->notify_text);
        int x0 = (MATRIX_W - tw) / 2;
        if (tw > MATRIX_W - 2) {
            uint64_t elapsed = (t_ms > s->notify_start_ms) ? (t_ms - s->notify_start_ms) : 0;
            int max_scroll = tw + 8;
            int scroll = (elapsed > 550) ? (int)(((elapsed - 550) / 60ULL) % (uint64_t)max_scroll) : 0;
            x0 = 1 - scroll;
        }
        draw_text_5px_clipped(frame, s->notify_text, x0, 5, 0, MATRIX_W - 1, 255);
        float phase = (float)t_ms * 0.008f;
        for (int x = 0; x < MATRIX_W; x++) {
            float wave = 0.25f + 0.75f * (0.5f + 0.5f * sinf(phase + (float)x * 0.35f));
            uint8_t b = (uint8_t)(120.0f * wave);
            put_px(frame, x, 1, b);
            put_px(frame, MATRIX_W - 1 - x, 14, b);
        }
    } else if (s->canvas_show) {
        memcpy(frame, s->canvas_grid, sizeof(MatrixFrame));
    }
}

void apply_ring_notify_and_sunrise(RingFrame rgb, const RenderSnapshot *s, uint64_t t_ms) {
    if (s->sunrise_pct > 0) {
        float p = (float)s->sunrise_pct / 100.0f;
        float sr = fminf(255.0f, 110.0f + 145.0f * p);
        float sg = fminf(255.0f, 18.0f + 185.0f * p * p);
        float sb = fminf(255.0f, 4.0f + 120.0f * p * p * p);
        float alpha = fminf(1.0f, 0.25f + 0.75f * p);
        for (int i = 0; i < RING_N; i++) {
            rgb[i][0] = (uint8_t)((1.0f - alpha) * (float)rgb[i][0] + alpha * sr);
            rgb[i][1] = (uint8_t)((1.0f - alpha) * (float)rgb[i][1] + alpha * sg);
            rgb[i][2] = (uint8_t)((1.0f - alpha) * (float)rgb[i][2] + alpha * sb);
        }
    }
    if (s->ring_flash_show) {
        float pulse = 0.35f + 0.65f * (0.5f + 0.5f * sinf((float)t_ms * 0.014f));
        for (int i = 0; i < RING_N; i++) {
            rgb[i][0] = (uint8_t)((1.0f - pulse) * (float)rgb[i][0] + pulse * (float)s->ring_flash_rgb[0]);
            rgb[i][1] = (uint8_t)((1.0f - pulse) * (float)rgb[i][1] + pulse * (float)s->ring_flash_rgb[1]);
            rgb[i][2] = (uint8_t)((1.0f - pulse) * (float)rgb[i][2] + pulse * (float)s->ring_flash_rgb[2]);
        }
    }
}
