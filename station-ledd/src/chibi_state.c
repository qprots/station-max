#include <math.h>
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_util.h"

static ChibiState g_chibi = { 0 };

static void chibi_pick_walk_target(float min_x, float max_x, uint64_t t_ms) {
    float cur = g_chibi.x;
    float tgt = cur;
    for (int i = 0; i < 8; i++) {
        uint32_t r = chibi_rand(&g_chibi.rng);
        float cand = min_x + ((float)(r % 1000U) / 1000.0f) * (max_x - min_x);
        if (fabsf(cand - cur) >= 4.0f) {
            tgt = cand;
            break;
        }
    }
    if (fabsf(tgt - cur) < 2.0f) {
        tgt = (cur < (min_x + max_x) * 0.5f) ? max_x : min_x;
    }
    g_chibi.target_x = tgt;
    g_chibi.facing = (tgt < cur) ? 1 : 0;
    g_chibi.action = ACT_WALK;
    g_chibi.action_start_ms = t_ms;
    g_chibi.action_dur_ms = 5000ULL;
}

static void chibi_pick_emote(CharlotteState ch_state, uint64_t t_ms) {
    ChibiAct act = ACT_IDLE;
    uint64_t dur = 1600ULL;
    if (ch_state == CH_SPEAKING) {
        static const ChibiAct pool[5] = { ACT_HEART, ACT_DANCE, ACT_TWIRL, ACT_WAVE, ACT_WINK };
        static const uint64_t durs[5] = { 1900ULL, 2300ULL, 1600ULL, 1500ULL, 1500ULL };
        int idx = (int)(chibi_rand(&g_chibi.rng) % 5U);
        if ((int)pool[idx] == g_chibi.last_emote) idx = (idx + 1) % 5;
        act = pool[idx];
        dur = durs[idx];
    } else if (ch_state == CH_LISTENING) {
        uint32_t r = chibi_rand(&g_chibi.rng) % 10U;
        if (r < 4)      { act = ACT_IDLE;  dur = 1400ULL + (chibi_rand(&g_chibi.rng) % 800ULL); }
        else if (r < 6) { act = ACT_WAVE;  dur = 1400ULL; }
        else if (r < 8) { act = ACT_WINK;  dur = 1400ULL; }
        else            { act = ACT_HEART; dur = 1800ULL; }
        if ((int)act == g_chibi.last_emote && act != ACT_IDLE) act = ACT_IDLE;
    } else {
        act = ACT_THINK;
        dur = 2200ULL;
    }
    g_chibi.last_emote = (int)act;
    g_chibi.action = act;
    g_chibi.action_start_ms = t_ms;
    g_chibi.action_dur_ms = dur;
}

static void chibi_reset(CharlotteState ch_state, uint64_t t_ms) {
    g_chibi.inited = 1;
    g_chibi.rng = (uint32_t)(t_ms ^ 0xA53C9E17ULL);
    if (g_chibi.rng == 0) g_chibi.rng = 0xC4A7107Eu;
    g_chibi.x = 12.0f;
    g_chibi.target_x = 12.0f;
    g_chibi.facing = 0;
    g_chibi.walk_phase = 0.0f;
    g_chibi.last_emote = -1;
    g_chibi.prev_ch_state = (int)ch_state;
    g_chibi.action_start_ms = t_ms;
    if (ch_state == CH_CONNECTING) {
        g_chibi.action = ACT_THINK;
        g_chibi.action_dur_ms = 2000ULL;
        g_chibi.target_x = 15.0f;
    } else {
        g_chibi.action = ACT_WAVE;
        g_chibi.action_dur_ms = 1100ULL;
    }
}

static uint64_t chibi_step_state(CharlotteState ch_state, uint64_t t_ms) {
    if (!g_chibi.inited || t_ms < g_chibi.last_ms || (t_ms - g_chibi.last_ms) > 800ULL) {
        chibi_reset(ch_state, t_ms);
    }
    float dt = (float)(t_ms - g_chibi.last_ms) / 1000.0f;
    if (dt < 0.0f) dt = 0.0f;
    if (dt > 0.1f) dt = 0.1f;
    g_chibi.last_ms = t_ms;

    if ((int)ch_state != g_chibi.prev_ch_state) {
        g_chibi.prev_ch_state = (int)ch_state;
        g_chibi.action_start_ms = t_ms;
        if (ch_state == CH_CONNECTING) {
            chibi_pick_walk_target(8.0f, 16.0f, t_ms);
            g_chibi.action = ACT_THINK;
            g_chibi.action_dur_ms = 2600ULL;
        } else if (ch_state == CH_SPEAKING) {
            chibi_pick_emote(CH_SPEAKING, t_ms);
        } else {
            g_chibi.action = ACT_IDLE;
            g_chibi.action_dur_ms = 1200ULL;
        }
    }

    uint64_t el = t_ms - g_chibi.action_start_ms;
    if (ch_state == CH_CONNECTING) {
        g_chibi.action = ACT_THINK;
        if ((el % 3400ULL) < 1800ULL) {
            float dx = g_chibi.target_x - g_chibi.x;
            if (fabsf(dx) <= 0.25f) {
                g_chibi.target_x = (g_chibi.x > 12.0f) ? 8.0f : 16.0f;
                g_chibi.facing = (g_chibi.target_x < g_chibi.x) ? 1 : 0;
            } else {
                float step = fminf(3.0f * dt, fabsf(dx));
                g_chibi.x += (dx > 0.0f ? step : -step);
                g_chibi.facing = (dx < 0.0f) ? 1 : 0;
                g_chibi.walk_phase += dt * 4.2f;
            }
        }
    } else if (g_chibi.action == ACT_WALK) {
        float dx = g_chibi.target_x - g_chibi.x;
        float speed = (ch_state == CH_SPEAKING) ? 5.2f : 4.6f;
        if (fabsf(dx) <= 0.18f || el >= g_chibi.action_dur_ms) {
            g_chibi.x = clampf(g_chibi.target_x, 5.0f, 19.0f);
            chibi_pick_emote(ch_state, t_ms);
            el = 0;
        } else {
            float step = fminf(speed * dt, fabsf(dx));
            g_chibi.x += (dx > 0.0f ? step : -step);
            g_chibi.facing = (dx < 0.0f) ? 1 : 0;
            g_chibi.walk_phase += dt * (speed * 1.45f);
        }
    } else if (el >= g_chibi.action_dur_ms) {
        chibi_pick_walk_target(5.0f, 19.0f, t_ms);
        el = 0;
    }
    return el;
}

void render_charlotte_matrix(MatrixFrame frame, CharlotteState ch_state,
                             const float bands[MATRIX_W], uint64_t t_ms) {
    float voice_e = 0.0f;
    for (int i = 1; i <= 14; i++) voice_e += bands[i];
    voice_e /= 14.0f;

    uint64_t el = chibi_step_state(ch_state, t_ms);
    ChibiPoseParams p;
    chibi_fill_pose(&p, &g_chibi, ch_state, voice_e, el, t_ms);
    render_chibi_pose(frame, &p);
}
