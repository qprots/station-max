#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_render.h"
#include "ledd_text.h"
#include "ledd_util.h"

/* ── shared track marquee (top 5 rows) ─────────────────────────────── */
static void draw_track_marquee(MatrixFrame frame, const char *track, uint64_t t_ms) {
    char scroll_str[280];
    if (track && track[0]) {
        snprintf(scroll_str, sizeof(scroll_str), "%s   ", track);
    } else {
        snprintf(scroll_str, sizeof(scroll_str), "\xE2\x99\xAA MUSIC   ");
    }
    int msg_px = measure_text_px(scroll_str);
    if (msg_px <= 0) msg_px = 1;
    int scroll = (int)((t_ms / 90ULL) % (uint64_t)msg_px);
    draw_text_5px_clipped(frame, scroll_str, -scroll, 0, 0, MATRIX_W - 1, 255);
    if (-scroll + msg_px <= MATRIX_W - 1) {
        draw_text_5px_clipped(frame, scroll_str, -scroll + msg_px, 0, 0, MATRIX_W - 1, 255);
    }
}

static float clamp01(float v) {
    if (!isfinite(v)) return 0.0f;
    if (v < 0.0f) return 0.0f;
    if (v > 1.0f) return 1.0f;
    return v;
}

/* ── 1. Bars: classic 25-band vertical spectrum with peak dots ─────── */
static void draw_vis_bars(MatrixFrame frame, const float bands[MATRIX_W],
                          const float peaks[MATRIX_W]) {
    for (int x = 0; x < MATRIX_W; x++) {
        float bv = clamp01(bands[x]);
        float pv = clamp01(peaks[x]);
        float h = bv * 10.0f;
        int full = (int)floorf(h);
        float frac = h - (float)full;
        if (full < 0) full = 0;
        if (full > 10) { full = 10; frac = 0.0f; }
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

/* ── 2. Dots: 8-band LED dot-matrix graphic equalizer ──────────────── */
static void draw_vis_dots(MatrixFrame frame, const float bands[MATRIX_W],
                          const float peaks[MATRIX_W]) {
    static const int rows[6] = { 15, 13, 11, 9, 7, 5 };
    for (int b = 0; b < 8; b++) {
        int i0 = (b * MATRIX_W) / 8;
        int i1 = ((b + 1) * MATRIX_W) / 8;
        if (i1 <= i0) i1 = i0 + 1;
        float sum = 0.0f, mx = 0.0f, psum = 0.0f, pmx = 0.0f;
        int n = 0;
        for (int i = i0; i < i1 && i < MATRIX_W; i++, n++) {
            float v = clamp01(bands[i]);
            float p = clamp01(peaks[i]);
            sum += v;
            if (v > mx) mx = v;
            psum += p;
            if (p > pmx) pmx = p;
        }
        if (n <= 0) continue;
        float val = 0.55f * (sum / (float)n) + 0.45f * mx;
        float pval = fmaxf(val, 0.55f * (psum / (float)n) + 0.45f * pmx);
        int lit = (int)floorf(val * 6.0f + 0.12f);
        if (lit < 0) lit = 0;
        if (lit > 6) lit = 6;
        int x = 1 + b * 3;
        for (int k = 0; k < lit; k++) {
            uint8_t v = (uint8_t)(165 + k * 17);
            frame[rows[k]][x] = v;
            frame[rows[k]][x + 1] = v;
        }
        if (pval > 0.08f) {
            int pk = (int)roundf(pval * 5.0f);
            if (pk < 0) pk = 0;
            if (pk > 5) pk = 5;
            if (pk >= lit) {
                frame[rows[pk]][x] = 255;
                frame[rows[pk]][x + 1] = 255;
            }
        }
    }
}

/* ── 3. Mirror: symmetric left/right spectrum ("wings") ────────────── */
static void draw_vis_mirror(MatrixFrame frame, const float bands[MATRIX_W],
                            const float peaks[MATRIX_W]) {
    for (int x = 0; x < MATRIX_W; x++) {
        int k = (x > 12) ? (x - 12) : (12 - x); /* 0..12, center = bass */
        int idx = k * 2;
        if (idx > MATRIX_W - 1) idx = MATRIX_W - 1;
        int il = (idx > 0) ? idx - 1 : 0;
        int ir = (idx < MATRIX_W - 1) ? idx + 1 : MATRIX_W - 1;
        float bv = clamp01(0.25f * bands[il] + 0.50f * bands[idx] + 0.25f * bands[ir]);
        float pv = clamp01(0.25f * peaks[il] + 0.50f * peaks[idx] + 0.25f * peaks[ir]);
        float h = bv * 10.0f;
        int full = (int)floorf(h);
        float frac = h - (float)full;
        if (full < 0) full = 0;
        if (full > 10) { full = 10; frac = 0.0f; }
        for (int row = 0; row < full; row++) {
            frame[15 - row][x] = (uint8_t)(110 + (row * 130) / 9);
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

/* ── 4. Wave: smooth glowing spectrum curve with soft area fill ─────── */
static void draw_vis_wave(MatrixFrame frame, const float bands[MATRIX_W],
                          const float peaks[MATRIX_W], uint64_t t_ms) {
    float vals[MATRIX_W];
    for (int x = 0; x < MATRIX_W; x++) {
        float l = clamp01(bands[(x > 0) ? x - 1 : 0]);
        float c = clamp01(bands[x]);
        float r = clamp01(bands[(x < MATRIX_W - 1) ? x + 1 : MATRIX_W - 1]);
        vals[x] = 0.25f * l + 0.50f * c + 0.25f * r;
    }
    int prev_y = -1;
    for (int x = 0; x < MATRIX_W; x++) {
        int yi = 15 - (int)lroundf(vals[x] * 10.0f);
        if (yi < 5) yi = 5;
        if (yi > 15) yi = 15;

        /* soft stippled fill under the curve */
        for (int y = yi + 1; y < MATRIX_H; y++) {
            uint8_t fill = (uint8_t)(26 + ((y - yi) * 4));
            if (fill > 64) fill = 64;
            if (((x + y) & 1) == 0 || (y >= 14)) {
                if (fill > frame[y][x]) frame[y][x] = fill;
            }
        }
        /* line: connect from previous column with a bright vertical span */
        int y0 = (prev_y < 0) ? yi : prev_y;
        int lo = (y0 < yi) ? y0 : yi;
        int hi = (y0 > yi) ? y0 : yi;
        for (int y = lo; y <= hi; y++) {
            frame[y][x] = 255;
        }
        /* glowing halo above/below the trace */
        float shimmer = 0.5f + 0.5f * sinf((float)t_ms * 0.006f + (float)x * 0.45f);
        uint8_t glow = (uint8_t)(85 + 65 * shimmer);
        if (yi + 1 < MATRIX_H && frame[yi + 1][x] < glow) frame[yi + 1][x] = glow;
        if (yi - 1 >= 5 && frame[yi - 1][x] < glow) frame[yi - 1][x] = glow;

        float pv = clamp01(peaks[x]);
        if (pv > 0.08f) {
            int py = 15 - (int)roundf(pv * 9.0f);
            if (py < 5) py = 5;
            if (py < yi) {
                uint8_t pkv = (uint8_t)(120 + 40 * shimmer);
                if (frame[py][x] < pkv) frame[py][x] = pkv;
            }
        }
        prev_y = yi;
    }
}

/* ── 5. Charlotte dances to the music ──────────────────────────────── */
typedef struct {
    int inited;
    uint64_t last_ms;
    float phase;
    int beat;
    float energy;
    float bass;
    float mid;
    float x;
} VisDanceState;

static VisDanceState g_dance;

static void draw_dance_side_spectrum(MatrixFrame frame, const float bands[MATRIX_W],
                                     const float peaks[MATRIX_W], float energy) {
    const int hmax = 14; /* rows 15..2 */
    for (int side = 0; side < 2; side++) {
        for (int bar = 0; bar < 5; bar++) {
            int g = side * 5 + bar;
            int i0 = (g * MATRIX_W) / 10;
            int i1 = ((g + 1) * MATRIX_W) / 10;
            if (i1 <= i0) i1 = i0 + 1;
            float sum = 0.0f, mx = 0.0f, psum = 0.0f, pmx = 0.0f;
            int n = 0;
            for (int i = i0; i < i1 && i < MATRIX_W; i++, n++) {
                float v = clamp01(bands[i]);
                float p = clamp01(peaks[i]);
                sum += v;
                if (v > mx) mx = v;
                psum += p;
                if (p > pmx) pmx = p;
            }
            if (n <= 0) continue;
            float val = 0.50f * (sum / (float)n) + 0.50f * mx;
            val = clamp01(val * (0.90f + 0.18f * energy));
            float pval = fmaxf(val, 0.5f * (psum / (float)n) + 0.5f * pmx);
            int x = (side == 0) ? bar : (20 + bar);

            float h = val * (float)hmax;
            int full = (int)floorf(h);
            float frac = h - (float)full;
            if (full < 0) full = 0;
            if (full > hmax) { full = hmax; frac = 0.0f; }
            for (int r = 0; r < full; r++) {
                int y = 15 - r;
                uint8_t v = (uint8_t)(95 + (r * 140) / (hmax - 1));
                if (v > frame[y][x]) frame[y][x] = v;
            }
            if (full < hmax && frac > 0.10f) {
                uint8_t v = (uint8_t)(frac * 210.0f);
                int y = 15 - full;
                if (v > frame[y][x]) frame[y][x] = v;
            }
            int pk = (int)roundf(pval * (float)(hmax - 1));
            if (pk > 0) {
                if (pk > hmax - 1) pk = hmax - 1;
                frame[15 - pk][x] = 255;
            }
        }
    }
}

static void draw_vis_charlotte(MatrixFrame frame, const float bands[MATRIX_W],
                               const float peaks[MATRIX_W], uint64_t t_ms) {
    VisDanceState *d = &g_dance;
    if (!d->inited || t_ms < d->last_ms || (t_ms - d->last_ms) > 600ULL) {
        memset(d, 0, sizeof(*d));
        d->inited = 1;
        d->last_ms = t_ms;
        d->x = 12.0f;
    }
    float dt = (float)(t_ms - d->last_ms) / 1000.0f;
    d->last_ms = t_ms;
    if (dt < 0.0f) dt = 0.0f;
    if (dt > 0.10f) dt = 0.10f;

    float bass = 0.0f, mid = 0.0f, high = 0.0f;
    for (int i = 0; i < 6; i++) bass += clamp01(bands[i]);
    for (int i = 6; i < 15; i++) mid += clamp01(bands[i]);
    for (int i = 15; i < MATRIX_W; i++) high += clamp01(bands[i]);
    bass /= 6.0f;
    mid /= 9.0f;
    high /= 10.0f;
    float energy = clamp01(bass * 0.45f + mid * 0.35f + high * 0.20f);

    float smooth = clampf(dt * 9.0f, 0.0f, 1.0f);
    d->bass   += (bass - d->bass) * smooth;
    d->mid    += (mid - d->mid) * smooth;
    d->energy += (energy - d->energy) * smooth;

    /* Dance tempo follows the music energy: ~1.4..4.4 beats/sec. */
    float rate = 1.4f + 3.0f * d->energy;
    d->phase += dt * rate;
    while (d->phase >= 1.0f) {
        d->phase -= 1.0f;
        d->beat++;
    }

    draw_dance_side_spectrum(frame, bands, peaks, d->energy);

    int beat4 = d->beat & 3;
    float pulse = 1.0f - d->phase; /* 1 right after a beat, decays to 0 */
    float target_x = (beat4 < 2) ? 10.0f : 14.0f;
    d->x += (target_x - d->x) * clampf(dt * 7.0f, 0.0f, 1.0f);
    int cx = (int)lroundf(d->x);
    if (cx < 10) cx = 10;
    if (cx > 14) cx = 14;

    int dy = 0;
    if (pulse > 0.55f) dy = (d->bass > 0.52f && pulse > 0.70f) ? -2 : -1;
    else if (beat4 == 0 && pulse > 0.35f) dy = -1;

    int mouth = 1;
    if (d->mid > 0.52f) mouth = 3;
    else if (d->mid > 0.28f) mouth = 2;

    ChibiPoseParams p;
    memset(&p, 0, sizeof(p));
    p.cx = cx;
    p.dy = dy;
    p.pose = CHIBI_POSE_FRONT;
    p.flip = 0;
    p.action = ACT_DANCE;
    p.eye = (beat4 == 3 && d->phase < 0.38f) ? EYE_WINK : EYE_HAPPY;
    p.gaze_y = 0;
    p.mouth = mouth;
    p.blush = 1;
    p.tail_lift = (dy < 0);
    p.walk_step = 0;
    p.dance_beat = beat4;
    p.wave_frame = 0;
    p.t_ms = t_ms;
    p.prog = d->phase;
    render_chibi_pose(frame, &p);
}

void render_visualizer(MatrixFrame frame, const char *track, VisualizerMode mode,
                       const float bands[MATRIX_W], const float peaks[MATRIX_W], uint64_t t_ms) {
    if (mode != VIS_CHARLOTTE) {
        draw_track_marquee(frame, track, t_ms);
    }
    switch (mode) {
        case VIS_DOTS:      draw_vis_dots(frame, bands, peaks); break;
        case VIS_MIRROR:    draw_vis_mirror(frame, bands, peaks); break;
        case VIS_WAVE:      draw_vis_wave(frame, bands, peaks, t_ms); break;
        case VIS_CHARLOTTE: draw_vis_charlotte(frame, bands, peaks, t_ms); break;
        case VIS_BARS:
        default:            draw_vis_bars(frame, bands, peaks); break;
    }
}
