#include <math.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

int get_android_volume(void) {
    char out[256];
    const char *argv[] = { "/system/bin/service", "call", "audio", "12", "i32", "3", NULL };
    if (run_argv_as_shell(argv, out, sizeof(out), 1) != 0) return -1;
    char *p = strstr(out, "Parcel(");
    if (!p) return -1;
    unsigned int w0 = 0, w1 = 0;
    if (sscanf(p + 7, " %x %x", &w0, &w1) == 2 && w0 == 0 && w1 <= 100) {
        return (int)w1;
    }
    return -1;
}

int set_android_volume(int vol) {
    if (vol < 0) vol = 0;
    if (vol > 100) vol = 100;
    char vbuf[16], out[128];
    snprintf(vbuf, sizeof(vbuf), "%d", vol);
    const char *argv[] = {
        "/system/bin/service", "call", "audio", "7",
        "i32", "3", "i32", vbuf, "i32", "0", "s16", "com.android.shell", NULL
    };
    return run_argv_as_shell(argv, out, sizeof(out), 1);
}

static int android_to_step(int android_vol) {
    int lvl = (int)lroundf((float)android_vol / 5.0f);
    if (lvl < 0) return 0;
    if (lvl > VOL_STEPS) return VOL_STEPS;
    return lvl;
}

void *vol_thread(void *arg) {
    (void)arg;
    int init_v = get_android_volume();
    if (init_v >= 0) {
        int lvl = android_to_step(init_v);
        pthread_mutex_lock(&g_state.mtx);
        g_state.vol_android = init_v;
        g_state.vol_level = lvl;
        if (lvl > 0) g_state.vol_pre_mute = lvl;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("initial STREAM_MUSIC=%d -> level %d/%d", init_v, lvl, VOL_STEPS);
    }

    int poll_ticks = 0;
    int pending_android = -1;
    uint64_t last_busy_ms = 0;
    while (g_running) {
        uint64_t t = now_ms();
        int need_set = 0, target_android = 0, lvl = 0;
        int busy_now = 0;

        pthread_mutex_lock(&g_state.mtx);
        busy_now = (g_state.charlotte_state == CH_CONNECTING ||
                    g_state.charlotte_state == CH_SPEAKING);
        if (g_state.vol_dirty && t >= g_state.vol_apply_after_ms) {
            g_state.vol_dirty = 0;
            lvl = g_state.vol_level;
            target_android = lvl * 5;
            need_set = 1;
        }
        pthread_mutex_unlock(&g_state.mtx);
        if (busy_now) last_busy_ms = t;

        if (need_set) {
            if (set_android_volume(target_android) == 0) {
                pthread_mutex_lock(&g_state.mtx);
                g_state.vol_android = target_android;
                g_state.last_set_ms = now_ms();
                pthread_mutex_unlock(&g_state.mtx);
                if (pending_android >= 0) {
                    log_msg("external volume pending cleared by local set: android=%d", pending_android);
                    pending_android = -1;
                }
                log_msg("volume set: level=%d/20 (android=%d)", lvl, target_android);
            }
            poll_ticks = 0;
        } else if (++poll_ticks >= 8) {
            poll_ticks = 0;
            int cur_v = get_android_volume();
            if (cur_v >= 0) {
                int deferred = 0, resolved = 0, restored = 0, external = 0;
                int ext_old = 0, ext_new = 0;
                int had_pending = (pending_android >= 0);
                uint64_t now_t = now_ms();
                pthread_mutex_lock(&g_state.mtx);
                int cur_busy = (g_state.charlotte_state == CH_CONNECTING ||
                                g_state.charlotte_state == CH_SPEAKING);
                if (!g_state.vol_dirty && (now_t - g_state.last_set_ms) > 350ULL) {
                    if (cur_v != g_state.vol_android) {
                        int new_lvl = android_to_step(cur_v);
                        if (cur_busy) {
                            /* Stock Alice/SmartVolume temporarily changes STREAM_MUSIC
                               during a response (e.g. 50 -> 30) and restores it when TTS
                               ends. Defer it until the response settles instead of
                               flashing a fake volume level on the LED matrix. */
                            deferred = 1;
                            ext_old = g_state.vol_level;
                            ext_new = new_lvl;
                            g_state.vol_android = cur_v;
                            pending_android = cur_v;
                            g_state.vol_dirty = 0;
                        } else if (pending_android >= 0) {
                            /* Still inside the post-response grace window: track the
                               latest raw value; resolution happens below. */
                            g_state.vol_android = cur_v;
                            pending_android = cur_v;
                        } else if (new_lvl == g_state.vol_level) {
                            /* Different raw Android step in the same LED step (or a
                               restored temporary value): no HUD event needed. */
                            resolved = 1;
                            ext_old = g_state.vol_level;
                            ext_new = new_lvl;
                            g_state.vol_android = cur_v;
                            g_state.vol_dirty = 0;
                        } else {
                            external = 1;
                            ext_old = g_state.vol_level;
                            ext_new = new_lvl;
                            g_state.vol_android = cur_v;
                            state_record_vol_event(new_lvl, new_lvl - ext_old,
                                                   (new_lvl >= ext_old) ? 1 : -1,
                                                   now_t, 2300ULL, 0ULL);
                            g_state.vol_dirty = 0;
                        }
                    } else if (pending_android >= 0 && !cur_busy &&
                               (now_t - last_busy_ms) >= 1000ULL) {
                        /* Speech ended and STREAM_MUSIC has been stable for 1 s. */
                        int new_lvl = android_to_step(cur_v);
                        ext_old = g_state.vol_level;
                        ext_new = new_lvl;
                        pending_android = -1;
                        if (new_lvl == ext_old) {
                            restored = 1;
                            g_state.vol_dirty = 0;
                        } else {
                            external = 1;
                            state_record_vol_event(new_lvl, new_lvl - ext_old,
                                                   (new_lvl >= ext_old) ? 1 : -1,
                                                   now_t, 2300ULL, 0ULL);
                            g_state.vol_dirty = 0;
                        }
                    }
                }
                pthread_mutex_unlock(&g_state.mtx);
                if (deferred) {
                    log_msg("external volume change deferred during Alice speech: android=%d -> level=%d/20 (kept %d/20)",
                            cur_v, ext_new, ext_old);
                } else if (external) {
                    log_msg("external volume change%s: android=%d -> level=%d/20",
                            had_pending ? " (after Alice speech)" : "", cur_v, ext_new);
                } else if (restored) {
                    log_msg("external volume change suppressed (restored after Alice speech): android=%d -> level=%d/20",
                            cur_v, ext_new);
                } else if (resolved) {
                    log_msg("external volume change ignored (same level): android=%d -> level=%d/20",
                            cur_v, ext_new);
                }
                if (cur_busy) last_busy_ms = now_t;
            }
        }
        usleep(35000);
    }
    return NULL;
}
