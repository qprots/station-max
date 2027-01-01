#include <stdio.h>
#include <string.h>
#include "ledd_state.h"
#include "ledd_util.h"

LeddState g_state;

void state_init(void) {
    memset(&g_state, 0, sizeof(g_state));
    pthread_mutex_init(&g_state.mtx, NULL);
    pthread_mutex_init(&g_state.bl_mtx, NULL);
    g_state.utc_offset_sec = 3 * 3600;
    g_state.vol_level = 2;
    g_state.vol_pre_mute = 4;
    g_state.vol_android = 10;
    g_state.charlotte_state = CH_OFFLINE;
    g_state.als_lux = -1.0f;
    g_state.fb4_bl = 80;
    g_state.fb5_bl = 128;
    g_state.matrix_manual = -1;
    g_state.ring_manual = -1;
    int cm = 0;
    if (read_manual_cfg(CFG_CLOCK_MODE_PATH, 0, 3, &cm)) {
        if (cm == 1) g_state.clock_mode = CLOCK_AQUARIUM;
        else if (cm == 2) g_state.clock_mode = CLOCK_CHARLOTTE;
        else if (cm == 3) g_state.clock_mode = CLOCK_WEATHER;
        else g_state.clock_mode = CLOCK_CLASSIC;
    } else {
        g_state.clock_mode = CLOCK_CLASSIC;
    }
    int yv = 1;
    if (read_manual_cfg(CFG_YANDEX_VIS_PATH, 0, 1, &yv)) g_state.yandex_vis = yv;
    else g_state.yandex_vis = 1;
    int vm = VIS_BARS;
    if (read_manual_cfg(CFG_VIS_MODE_PATH, VIS_BARS, VIS_CHARLOTTE, &vm)) {
        g_state.visualizer_mode = (VisualizerMode)vm;
    } else {
        g_state.visualizer_mode = VIS_BARS;
    }
    int wper = 1;
    if (read_manual_cfg(CFG_WEATHER_PERIODIC_PATH, 0, 1, &wper)) g_state.weather_periodic = wper;
    else g_state.weather_periodic = 1;
    int wpsec = 300;
    if (read_manual_cfg(CFG_WEATHER_PERIOD_PATH, 10, 3600, &wpsec)) g_state.weather_period_sec = wpsec;
    else g_state.weather_period_sec = 300;
    int wdsec = 15;
    if (read_manual_cfg(CFG_WEATHER_DURATION_PATH, 1, 3600, &wdsec)) g_state.weather_duration_sec = wdsec;
    else g_state.weather_duration_sec = 15;
    g_state.weather_period_anchor_ms = now_ms();
    g_state.api_demo_mode = DEMO_NONE;
    g_state.bt_overlay_kind = BT_OV_NONE;
}

void state_record_vol_event(int new_lvl, int delta, int dir, uint64_t t_ms,
                            uint64_t overlay_ms, uint64_t apply_delay_ms) {
    if (new_lvl < 0) new_lvl = 0;
    if (new_lvl > VOL_STEPS) new_lvl = VOL_STEPS;
    if (new_lvl != g_state.vol_level) {
        g_state.vol_level = new_lvl;
        if (new_lvl > 0) g_state.vol_pre_mute = new_lvl;
        g_state.vol_dirty = 1;
        g_state.vol_apply_after_ms = t_ms + apply_delay_ms;
    }
    g_state.vol_overlay_until_ms = t_ms + overlay_ms;
    g_state.vol_bounce_ms = t_ms;
    g_state.vol_dir = dir;
    g_state.vol_event_seq++;
    g_state.vol_event_delta = delta;
}

void state_set_demo(DemoMode mode, uint64_t t_ms) {
    uint64_t dur = 4500ULL;
    if (mode == DEMO_LISTEN || mode == DEMO_THINK || mode == DEMO_SPEAK) dur = 8500ULL;
    else if (mode == DEMO_CALIBRATE) dur = 8000ULL;
    else if (mode == DEMO_AQUARIUM) dur = 10000ULL;
    else if (mode == DEMO_FLIP_CLOCK) dur = 11000ULL;
    else if (mode == DEMO_VOLUME) dur = 6500ULL;

    pthread_mutex_lock(&g_state.mtx);
    g_state.api_demo_mode = mode;
    g_state.api_demo_until_ms = (mode != DEMO_NONE) ? (t_ms + dur) : 0;
    if (mode == DEMO_VOLUME) {
        g_state.vol_overlay_until_ms = t_ms + 6500ULL;
        g_state.vol_bounce_ms = t_ms;
        g_state.vol_event_seq++;
        g_state.vol_event_delta = 1;
    }
    pthread_mutex_unlock(&g_state.mtx);
}

const char *charlotte_state_name(CharlotteState s) {
    switch (s) {
        case CH_IDLE: return "IDLE";
        case CH_WAKE: return "WAKE_WAIT";
        case CH_CONNECTING: return "CONNECTING";
        case CH_LISTENING: return "LISTENING";
        case CH_SPEAKING: return "SPEAKING";
        default: return "OFFLINE";
    }
}

const char *clock_mode_name(ClockMode m) {
    if (m == CLOCK_AQUARIUM) return "aquarium";
    if (m == CLOCK_CHARLOTTE) return "charlotte";
    if (m == CLOCK_WEATHER) return "weather";
    return "classic";
}

const char *visualizer_mode_name(VisualizerMode m) {
    if (m == VIS_DOTS) return "dots";
    if (m == VIS_MIRROR) return "mirror";
    if (m == VIS_WAVE) return "wave";
    if (m == VIS_CHARLOTTE) return "charlotte";
    return "bars";
}

void state_take_snapshot(uint64_t t_ms, int vol_chibi_busy, RenderSnapshot *out) {
    memset(out, 0, sizeof(*out));
    pthread_mutex_lock(&g_state.mtx);
    out->utc_offset_sec = g_state.utc_offset_sec;
    memcpy(out->bands, g_state.bands, sizeof(out->bands));
    memcpy(out->peaks, g_state.peaks, sizeof(out->peaks));
    snprintf(out->track, sizeof(out->track), "%s", g_state.track);
    int audio_live = (g_state.last_audio_ms > 0) && ((t_ms - g_state.last_audio_ms) < 1500ULL);
    int audio_present = audio_live || g_state.audio_sustained;
    int bt_audio = g_state.bt_connected && g_state.audio_sustained && audio_live;
    /* Do not trust stale media_session state alone (paused VLC keeps state=3):
       VU meter is shown only while real audio is present on the loopback. */
    int allow_media = g_state.media_playing_other ||
                      (g_state.media_playing_yandex && g_state.yandex_vis) ||
                      (g_state.audio_media_stream && !g_state.media_playing_yandex);
    out->active = (allow_media && audio_present) || bt_audio;
    out->vol_lvl = g_state.vol_level;
    out->vol_show = (t_ms < g_state.vol_overlay_until_ms) || vol_chibi_busy;
    out->vol_bounce = g_state.vol_bounce_ms;
    out->vol_dir = g_state.vol_dir;
    out->vol_seq = g_state.vol_event_seq;
    out->vol_delta = g_state.vol_event_delta;
    out->mic_muted = g_state.mic_muted;
    out->mic_show = (t_ms < g_state.mic_overlay_until_ms);
    out->ch_state = g_state.charlotte_state;
    out->bt_pairing = g_state.bt_pairing;
    out->bt_connected = g_state.bt_connected;
    snprintf(out->bt_dev, sizeof(out->bt_dev), "%s", g_state.bt_device);
    out->bt_kind = (t_ms < g_state.bt_overlay_until_ms) ? g_state.bt_overlay_kind : BT_OV_NONE;
    out->clock_mode = g_state.clock_mode;
    out->visualizer_mode = g_state.visualizer_mode;
    out->api_demo = (t_ms < g_state.api_demo_until_ms) ? g_state.api_demo_mode : DEMO_NONE;
    out->timer_active = g_state.timer_active;
    out->timer_ringing = g_state.timer_ringing;
    out->timer_kind = g_state.timer_kind;
    out->timer_total_sec = g_state.timer_total_sec;
    int rem = g_state.timer_rem_sec;
    if (out->timer_active && g_state.timer_sync_ms > 0 && t_ms > g_state.timer_sync_ms) {
        int elapsed_s = (int)((t_ms - g_state.timer_sync_ms) / 1000ULL);
        rem = (elapsed_s < rem) ? (rem - elapsed_s) : 0;
    }
    out->timer_rem_sec = rem;
    /* Show the countdown for the whole active timer, not only in the last
       minute or during the short peek window: when stock Alice sets a timer
       while the LED daemon owns the display, this is the only countdown. */
    out->timer_show = out->timer_ringing || out->timer_active;
    out->weather_valid = g_state.weather_valid;
    out->weather_temp = g_state.weather_temp;
    out->weather_code = g_state.weather_code;
    out->weather_is_day = g_state.weather_is_day;
    int periodic_peek = 0;
    if (g_state.weather_periodic && g_state.weather_period_sec > 0 && g_state.weather_duration_sec > 0) {
        uint64_t period_ms = (uint64_t)g_state.weather_period_sec * 1000ULL;
        uint64_t dur_ms = (uint64_t)g_state.weather_duration_sec * 1000ULL;
        uint64_t elapsed = (t_ms >= g_state.weather_period_anchor_ms)
                ? (t_ms - g_state.weather_period_anchor_ms) : 0ULL;
        uint64_t phase = elapsed % period_ms;
        if (dur_ms >= period_ms) periodic_peek = 1;
        else periodic_peek = (phase >= period_ms - dur_ms);
    }
    periodic_peek = periodic_peek
            && !out->active
            && out->ch_state != CH_LISTENING && out->ch_state != CH_SPEAKING;
    int clock_weather = (out->clock_mode == CLOCK_WEATHER && g_state.weather_valid && !out->active);
    out->weather_show = g_state.weather_valid
            && (t_ms < g_state.weather_peek_until_ms || periodic_peek || clock_weather);
    snprintf(out->notify_text, sizeof(out->notify_text), "%s", g_state.notify_text);
    out->notify_start_ms = g_state.notify_start_ms;
    out->notify_show = (t_ms < g_state.notify_until_ms) && (g_state.notify_text[0] != 0);
    memcpy(out->canvas_grid, g_state.canvas_grid, sizeof(out->canvas_grid));
    out->canvas_show = (t_ms < g_state.canvas_until_ms);
    memcpy(out->ring_flash_rgb, g_state.ring_flash_rgb, sizeof(out->ring_flash_rgb));
    out->ring_flash_show = (t_ms < g_state.ring_flash_until_ms);
    out->sunrise_pct = g_state.sunrise_pct;
    pthread_mutex_unlock(&g_state.mtx);
}
