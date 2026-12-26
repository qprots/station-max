#include <pthread.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_display.h"
#include "ledd_http.h"
#include "ledd_json.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_util.h"

static int focus_contains(const char *needle) {
    char out[512];
    if (run_cmd_as_shell("/system/bin/sh", "-c",
                         "/system/bin/dumpsys window windows | /system/bin/grep mCurrentFocus",
                         out, sizeof(out), 1) != 0) {
        return 0;
    }
    return strstr(out, needle) != NULL;
}

static void *bt_accept_pair_thread(void *arg) {
    (void)arg;
    usleep(600000);
    if (focus_contains("BluetoothPairingDialog")) {
        int rc = inject_key_uinput(353);
        log_msg("auto-confirming BluetoothPairingDialog via uinput KEY_SELECT rc=%d", rc);
    } else {
        log_msg("btAcceptPair skipped: dialog not focused");
    }
    return NULL;
}

static void *spotify_autoplay_thread(void *arg) {
    (void)arg;
    usleep(1200000);
    int focused = 0;
    for (int i = 0; i < 10; i++) {
        if (focus_contains("com.spotify.tv.android")) {
            focused = 1;
            break;
        }
        usleep(400000);
    }
    if (!focused) {
        log_msg("spotifyAutoPlay skipped: Spotify not focused");
        return NULL;
    }
    usleep(1500000);
    if (focus_contains("com.spotify.tv.android")) {
        int rc = inject_key_uinput(353);
        log_msg("spotifyAutoPlay -> uinput KEY_SELECT rc=%d", rc);
    }
    return NULL;
}

static DemoMode parse_demo_mode(const char *name) {
    if (strcmp(name, "volume") == 0) return DEMO_VOLUME;
    if (strcmp(name, "listen") == 0) return DEMO_LISTEN;
    if (strcmp(name, "think") == 0) return DEMO_THINK;
    if (strcmp(name, "speak") == 0 || strcmp(name, "chibi") == 0) return DEMO_SPEAK;
    if (strcmp(name, "bluetooth") == 0) return DEMO_BLUETOOTH;
    if (strcmp(name, "calibrate") == 0) return DEMO_CALIBRATE;
    if (strcmp(name, "aquarium") == 0) return DEMO_AQUARIUM;
    if (strcmp(name, "flip") == 0 || strcmp(name, "charlotte_clock") == 0) return DEMO_FLIP_CLOCK;
    if (strcmp(name, "weather") == 0) return DEMO_WEATHER;
    return DEMO_NONE;
}

static int apply_display_controls(const char *body) {
    int need_bl = 0, ival = 0, bval = 0;
    if (json_get_int(body, "matrixBrightness", &ival)) {
        if (ival < 0) unlink(CFG_BL_PATH);
        else write_cfg_int(CFG_BL_PATH, (ival > 200) ? 200 : ival);
        need_bl = 1;
    }
    if (json_get_int(body, "ringBrightness", &ival)) {
        if (ival < 0) unlink(CFG_RING_BL_PATH);
        else write_cfg_int(CFG_RING_BL_PATH, (ival > 255) ? 255 : ival);
        need_bl = 1;
    }
    if (json_get_bool(body, "matrixEnabled", &bval)) {
        if (bval) unlink(CFG_MATRIX_OFF_PATH);
        else write_cfg_int(CFG_MATRIX_OFF_PATH, 1);
        need_bl = 1;
    }
    if (json_get_bool(body, "ringEnabled", &bval)) {
        if (bval) unlink(CFG_RING_OFF_PATH);
        else write_cfg_int(CFG_RING_OFF_PATH, 1);
        need_bl = 1;
    }
    return need_bl;
}

static void apply_bt_controls(const char *body, uint64_t t) {
    int bval = 0;
    char sval[64];
    if (json_get_str(body, "btDevice", sval, sizeof(sval))) {
        pthread_mutex_lock(&g_state.mtx);
        snprintf(g_state.bt_device, sizeof(g_state.bt_device), "%s", sval);
        pthread_mutex_unlock(&g_state.mtx);
    }
    if (json_get_bool(body, "btPairing", &bval)) {
        pthread_mutex_lock(&g_state.mtx);
        int prev = g_state.bt_pairing;
        g_state.bt_pairing = bval;
        if (bval && !prev) {
            g_state.bt_overlay_kind = BT_OV_PAIRING;
            g_state.bt_overlay_until_ms = t + 3200ULL;
        }
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("api btPairing -> %d", bval);
    }
    if (json_get_bool(body, "btConnected", &bval)) {
        pthread_mutex_lock(&g_state.mtx);
        int prev = g_state.bt_connected;
        g_state.bt_connected = bval;
        if (bval != prev) {
            g_state.bt_overlay_kind = bval ? BT_OV_CONNECTED : BT_OV_DISCONNECTED;
            g_state.bt_overlay_until_ms = t + 3200ULL;
        }
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("api btConnected -> %d", bval);
    }
    if (json_get_bool(body, "btAcceptPair", &bval) && bval) {
        pthread_t bt_th;
        if (pthread_create(&bt_th, NULL, bt_accept_pair_thread, NULL) == 0) pthread_detach(bt_th);
    }
    if (json_get_bool(body, "spotifyAutoPlay", &bval) && bval) {
        pthread_t sp_th;
        if (pthread_create(&sp_th, NULL, spotify_autoplay_thread, NULL) == 0) pthread_detach(sp_th);
    }
}

void handle_http_control(int cfd, const char *body) {
    uint64_t t = now_ms();
    int ival = 0, bval = 0;
    char sval[64];

    if (json_get_int(body, "vol", &ival)) {
        if (ival < 0) ival = 0;
        if (ival > VOL_STEPS) ival = VOL_STEPS;
        pthread_mutex_lock(&g_state.mtx);
        int old = g_state.vol_level;
        state_record_vol_event(ival, ival - old, (ival >= old) ? 1 : -1, t, 2600ULL, 0ULL);
        pthread_mutex_unlock(&g_state.mtx);
    }
    if (json_get_int(body, "volDelta", &ival)) {
        pthread_mutex_lock(&g_state.mtx);
        state_record_vol_event(g_state.vol_level + ival, ival, (ival >= 0) ? 1 : -1, t, 2600ULL, 0ULL);
        pthread_mutex_unlock(&g_state.mtx);
    }

    int need_bl = apply_display_controls(body);
    apply_bt_controls(body, t);
    apply_timer_controls(body, t);
    need_bl |= apply_weather_and_night_controls(body, t);
    apply_notify_and_canvas_controls(body, t);

    if (json_get_str(body, "tvAction", sval, sizeof(sval))) {
        handle_tv_control(sval);
    }

    if (json_get_str(body, "clockMode", sval, sizeof(sval))) {
        ClockMode cm = CLOCK_CLASSIC;
        if (strcmp(sval, "aquarium") == 0) cm = CLOCK_AQUARIUM;
        else if (strcmp(sval, "charlotte") == 0) cm = CLOCK_CHARLOTTE;
        else if (strcmp(sval, "weather") == 0) cm = CLOCK_WEATHER;
        write_cfg_int(CFG_CLOCK_MODE_PATH, (int)cm);
        pthread_mutex_lock(&g_state.mtx);
        g_state.clock_mode = cm;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("api clockMode -> %s", clock_mode_name(cm));
    }

    if (json_get_str(body, "visualizerMode", sval, sizeof(sval))) {
        VisualizerMode vm = VIS_BARS;
        if (strcmp(sval, "dots") == 0) vm = VIS_DOTS;
        else if (strcmp(sval, "mirror") == 0) vm = VIS_MIRROR;
        else if (strcmp(sval, "wave") == 0) vm = VIS_WAVE;
        else if (strcmp(sval, "charlotte") == 0) vm = VIS_CHARLOTTE;
        write_cfg_int(CFG_VIS_MODE_PATH, (int)vm);
        pthread_mutex_lock(&g_state.mtx);
        g_state.visualizer_mode = vm;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("api visualizerMode -> %s", visualizer_mode_name(vm));
    }

    if (json_get_str(body, "demo", sval, sizeof(sval))) {
        DemoMode mode = parse_demo_mode(sval);
        state_set_demo(mode, t);
        log_msg("api demo -> %s (%d)", sval, (int)mode);
    }
    if (json_get_bool(body, "yandexVis", &bval)) {
        pthread_mutex_lock(&g_state.mtx);
        g_state.yandex_vis = bval ? 1 : 0;
        pthread_mutex_unlock(&g_state.mtx);
        write_cfg_int(CFG_YANDEX_VIS_PATH, bval ? 1 : 0);
        log_msg("api yandexVis -> %d", bval ? 1 : 0);
    }
    if (need_bl) apply_brightness(0);

    if (json_get_bool(body, "reboot", &bval) && bval) {
        log_msg("api requested reboot");
        send_http_json(cfd, 200, "OK", "{\"ok\":true,\"rebooting\":true}");
        close(cfd);
        usleep(250000);
        execl("/system/bin/reboot", "reboot", (char *)NULL);
        return;
    }
    send_http_json(cfd, 200, "OK", "{\"ok\":true}");
}
