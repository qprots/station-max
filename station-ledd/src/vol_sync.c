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
    while (g_running) {
        uint64_t t = now_ms();
        int need_set = 0, target_android = 0, lvl = 0;

        pthread_mutex_lock(&g_state.mtx);
        if (g_state.vol_dirty && t >= g_state.vol_apply_after_ms) {
            g_state.vol_dirty = 0;
            lvl = g_state.vol_level;
            target_android = lvl * 5;
            need_set = 1;
        }
        pthread_mutex_unlock(&g_state.mtx);

        if (need_set) {
            if (set_android_volume(target_android) == 0) {
                pthread_mutex_lock(&g_state.mtx);
                g_state.vol_android = target_android;
                g_state.last_set_ms = now_ms();
                pthread_mutex_unlock(&g_state.mtx);
                log_msg("volume set: level=%d/20 (android=%d)", lvl, target_android);
            }
            poll_ticks = 0;
        } else if (++poll_ticks >= 8) {
            poll_ticks = 0;
            int cur_v = get_android_volume();
            if (cur_v >= 0) {
                pthread_mutex_lock(&g_state.mtx);
                uint64_t now_t = now_ms();
                if (!g_state.vol_dirty && (now_t - g_state.last_set_ms) > 350ULL &&
                    cur_v != g_state.vol_android) {
                    int old_lvl = g_state.vol_level;
                    int new_lvl = android_to_step(cur_v);
                    g_state.vol_android = cur_v;
                    state_record_vol_event(new_lvl, new_lvl - old_lvl,
                                           (new_lvl >= old_lvl) ? 1 : -1, now_t, 2300ULL, 0ULL);
                    g_state.vol_dirty = 0;
                    log_msg("external volume change: android=%d -> level=%d/20", cur_v, new_lvl);
                }
                pthread_mutex_unlock(&g_state.mtx);
            }
        }
        usleep(35000);
    }
    return NULL;
}
