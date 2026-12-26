#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_config.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_util.h"

static void apply_api_demo_vol(RenderSnapshot *s, uint64_t t_ms, int is_new_mode) {
    static uint64_t demo_start_ms = 0;
    static int demo_last_step_lvl = -1;
    static uint64_t last_demo_bounce_ms = 0;
    static uint32_t demo_ev_seq = 0;

    if (is_new_mode) {
        demo_start_ms = t_ms;
        demo_last_step_lvl = 4;
        last_demo_bounce_ms = t_ms;
        demo_ev_seq++;
    }
    uint64_t el = t_ms - demo_start_ms;
    if (el < 700ULL)       s->vol_lvl = 4 + (int)((el * 2ULL) / 700ULL);
    else if (el < 2200ULL) s->vol_lvl = 6 + (int)(((el - 700ULL) * 3ULL) / 1500ULL);
    else if (el < 3200ULL) s->vol_lvl = 9 + (int)(((el - 2200ULL) * 7ULL) / 1000ULL);
    else                   s->vol_lvl = 16;

    if (s->vol_lvl != demo_last_step_lvl) {
        demo_ev_seq++;
        s->vol_delta = s->vol_lvl - demo_last_step_lvl;
        demo_last_step_lvl = s->vol_lvl;
        last_demo_bounce_ms = t_ms;
    }
    s->vol_bounce = last_demo_bounce_ms;
    s->vol_seq = demo_ev_seq;
    s->vol_dir = 1;
    s->vol_show = 1;
}

void apply_live_overrides(RenderSnapshot *s, uint64_t t_ms) {
    static DemoMode last_api_mode = DEMO_NONE;
    static uint64_t flip_demo_start_ms = 0;

    get_local_hhmmss(s->utc_offset_sec, &s->hh, &s->mm, &s->ss);

    if (s->api_demo == DEMO_VOLUME) {
        apply_api_demo_vol(s, t_ms, last_api_mode != DEMO_VOLUME);
    } else if (s->api_demo == DEMO_LISTEN) {
        s->ch_state = CH_LISTENING;
    } else if (s->api_demo == DEMO_THINK) {
        s->ch_state = CH_CONNECTING;
    } else if (s->api_demo == DEMO_SPEAK) {
        s->ch_state = CH_SPEAKING;
        float tf = (float)t_ms * 0.0085f;
        for (int x = 0; x < MATRIX_W; x++) {
            s->bands[x] = 0.25f + 0.50f * fabsf(sinf(tf + (float)x * 0.35f));
            s->peaks[x] = s->bands[x];
        }
    } else if (s->api_demo == DEMO_BLUETOOTH) {
        s->bt_pairing = 1;
        s->bt_kind = BT_OV_PAIRING;
    } else if (s->api_demo == DEMO_CALIBRATE) {
        s->cal_show = 1;
    } else if (s->api_demo == DEMO_AQUARIUM) {
        s->active = 0;
        s->clock_mode = CLOCK_AQUARIUM;
    } else if (s->api_demo == DEMO_FLIP_CLOCK) {
        if (last_api_mode != DEMO_FLIP_CLOCK) flip_demo_start_ms = t_ms;
        uint64_t el = t_ms - flip_demo_start_ms;
        s->active = 0;
        s->clock_mode = CLOCK_CHARLOTTE;
        if (el < 1800ULL) {
            s->hh = 13; s->mm = 29; s->ss = 58;
        } else {
            s->hh = 13; s->mm = 30; s->ss = (int)((el - 1800ULL) / 1000ULL) % 60;
        }
    } else if (s->api_demo == DEMO_WEATHER) {
        s->active = 0;
        s->weather_show = 1;
        if (!s->weather_valid) {
            s->weather_temp = 21;
            s->weather_code = 0;
            s->weather_is_day = 1;
        }
    }
    last_api_mode = s->api_demo;

    if (s->bt_kind == BT_OV_NONE && s->bt_pairing && !s->active) {
        s->bt_kind = BT_OV_IDLE_PAIRING;
    }
    if (s->active && s->track[0] == '\0' && s->bt_connected) {
        if (s->bt_dev[0]) snprintf(s->track, sizeof(s->track), "BT %s", s->bt_dev);
        else snprintf(s->track, sizeof(s->track), "BLUETOOTH");
    }
}

void update_demo_snapshot(const CliOptions *opt, uint64_t t_ms, uint64_t start_ms,
                          uint32_t *demo_seq, int *last_lvl, uint64_t *last_bounce,
                          RenderSnapshot *s) {
    memset(s, 0, sizeof(*s));
    s->ch_state = CH_OFFLINE;
    s->vol_dir = 1;
    if (opt->ch_demo) {
        uint64_t el = t_ms - start_ms;
        s->ch_state = (el < 4500ULL) ? CH_LISTENING : ((el < 7500ULL) ? CH_CONNECTING : CH_SPEAKING);
        float tf = (float)el * 0.009f;
        for (int x = 0; x < MATRIX_W; x++) {
            s->bands[x] = 0.25f + 0.55f * fabsf(sinf(tf + (float)x * 0.35f));
            s->peaks[x] = s->bands[x];
        }
    } else if (opt->vol_demo) {
        uint64_t el = (t_ms - start_ms) % 6500ULL;
        if (el < 700ULL)       s->vol_lvl = 4 + (int)((el * 2ULL) / 700ULL);
        else if (el < 2200ULL) s->vol_lvl = 6 + (int)(((el - 700ULL) * 3ULL) / 1500ULL);
        else if (el < 3200ULL) s->vol_lvl = 9 + (int)(((el - 2200ULL) * 7ULL) / 1000ULL);
        else                   s->vol_lvl = 16;
        if (s->vol_lvl != *last_lvl) {
            (*demo_seq)++;
            s->vol_delta = (*last_lvl >= 0) ? (s->vol_lvl - *last_lvl) : 1;
            *last_lvl = s->vol_lvl;
            *last_bounce = t_ms;
        }
        s->vol_bounce = *last_bounce;
        s->vol_seq = *demo_seq;
        s->vol_show = 1;
    } else if (opt->aquarium_demo) {
        s->active = 0;
        s->clock_mode = CLOCK_AQUARIUM;
        pthread_mutex_lock(&g_state.mtx);
        int off = g_state.utc_offset_sec;
        pthread_mutex_unlock(&g_state.mtx);
        get_local_hhmmss(off, &s->hh, &s->mm, &s->ss);
    } else if (opt->flip_demo) {
        uint64_t el = t_ms - start_ms;
        s->active = 0;
        s->clock_mode = CLOCK_CHARLOTTE;
        if (el < 1800ULL) {
            s->hh = 13; s->mm = 29; s->ss = 58;
        } else {
            s->hh = 13; s->mm = 30; s->ss = (int)((el - 1800ULL) / 1000ULL) % 60;
        }
    } else {
        s->active = 1;
        pthread_mutex_lock(&g_state.mtx);
        int off = g_state.utc_offset_sec;
        s->visualizer_mode = g_state.visualizer_mode;
        pthread_mutex_unlock(&g_state.mtx);
        get_local_hhmmss(off, &s->hh, &s->mm, &s->ss);
        snprintf(s->track, sizeof(s->track), "CHARLOTTE LIVE");
        float tf = (float)(t_ms - start_ms) * 0.006f;
        for (int x = 0; x < MATRIX_W; x++) {
            float v = 0.25f + 0.65f * fabsf(sinf(tf + (float)x * 0.42f)) * (0.6f + 0.4f * cosf(tf * 0.7f));
            s->bands[x] = v;
            s->peaks[x] = fminf(1.0f, v + 0.12f);
        }
    }
}
