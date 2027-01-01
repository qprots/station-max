#include <math.h>
#include "ledd_aquarium.h"
#include "ledd_config.h"
#include "ledd_flip_clock.h"
#include "ledd_render.h"

void render_ring_aquarium(RingFrame rgb, int ss, uint64_t t_ms) {
    float t_s = (float)t_ms / 1000.0f;
    float sec_frac = (float)ss + (float)(t_ms % 1000ULL) / 1000.0f;
    float pos = (sec_frac / 60.0f) * (float)RING_N;

    for (int i = 0; i < RING_N; i++) {
        float wave = 0.5f + 0.5f * sinf((float)i * 0.52f - t_s * 1.4f);
        float swell = 0.5f + 0.5f * cosf((float)i * 0.26f + t_s * 0.85f);
        float hue = 172.0f + 36.0f * (0.6f * wave + 0.4f * swell);
        float val = 0.22f + 0.24f * wave + 0.14f * swell;

        float d = fabsf((float)i - pos);
        if (d > (float)RING_N * 0.5f) d = (float)RING_N - d;
        float orb = expf(-(d * d) / 2.5f);
        if (orb > 0.05f) {
            hue = hue * (1.0f - 0.5f * orb) + 186.0f * (0.5f * orb);
            val = fminf(1.0f, val + 0.58f * orb);
        }
        hsv_to_rgb(hue, 0.88f, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}

void render_ring_flip_clock(RingFrame rgb, int ss, uint64_t t_ms) {
    float t_s = (float)t_ms / 1000.0f;
    if (flip_clock_is_clapping()) {
        static const float hues[3] = { 42.0f, 340.0f, 155.0f };
        for (int i = 0; i < RING_N; i++) {
            float beat = 0.5f + 0.5f * sinf(t_s * 10.5f + (float)i * 0.85f);
            float hue = hues[(i + (int)(t_ms / 180ULL)) % 3];
            float val = 0.30f + 0.65f * beat;
            hsv_to_rgb(hue, 0.72f, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
        }
        return;
    }

    float sec_frac = (float)ss + (float)(t_ms % 1000ULL) / 1000.0f;
    float pos = (sec_frac / 60.0f) * (float)RING_N;
    float flip_boost = flip_clock_is_flipping()
        ? (0.28f + 0.22f * fabsf(sinf(t_s * 9.0f)))
        : 0.0f;

    for (int i = 0; i < RING_N; i++) {
        float breath = 0.5f + 0.5f * sinf((float)i * 0.26f + t_s * 0.9f);
        float hue = 28.0f + 17.0f * breath;
        float val = 0.20f + 0.14f * breath + flip_boost;

        float d = fabsf((float)i - pos);
        if (d > (float)RING_N * 0.5f) d = (float)RING_N - d;
        float orb = expf(-(d * d) / 2.2f);
        float sat = 0.80f * (1.0f - 0.62f * orb);
        val = fminf(1.0f, val + 0.60f * orb);
        hsv_to_rgb(hue, sat, val, &rgb[i][0], &rgb[i][1], &rgb[i][2]);
    }
}
