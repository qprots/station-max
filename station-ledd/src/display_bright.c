#include <fcntl.h>
#include <math.h>
#include <stdio.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_display.h"
#include "ledd_state.h"
#include "ledd_util.h"

void attach_ring_triggers(void) {
    static const char *cols[3] = { "red", "green", "blue" };
    char path[96];
    int ok = 0;
    for (int i = 1; i <= RING_N; i++) {
        for (int c = 0; c < 3; c++) {
            snprintf(path, sizeof(path), "/sys/class/leds/station2:%s:ring%d/trigger", cols[c], i);
            int fd = open(path, O_WRONLY);
            if (fd >= 0) {
                if (write(fd, "led_ring_fb", 11) == 11) ok++;
                close(fd);
            }
        }
    }
    log_msg("attached %d/72 ring LEDs to led_ring_fb", ok);
}

static int read_ambient_lux(float *out_lux) {
    FILE *f = fopen(ALS_LUX_PATH, "r");
    if (!f) return -1;
    float lux = 0.0f;
    int ok = (fscanf(f, "%f", &lux) == 1);
    fclose(f);
    if (!ok) return -1;
    if (lux < 0.0f) lux = 0.0f;
    *out_lux = lux;
    return 0;
}

void init_light_sensor(void) {
    FILE *fe = fopen(ALS_EN_PATH, "w");
    if (fe) {
        fprintf(fe, "1\n");
        fclose(fe);
    }
    FILE *fg = fopen(ALS_GAIN_PATH, "w");
    if (fg) {
        fprintf(fg, "9\n");
        fclose(fg);
    }
}

static int slew_step(int cur, int target, int step) {
    if (cur < 0) return target;
    if (cur + step < target) return cur + step;
    if (cur - step > target) return cur - step;
    return target;
}

static int compute_channel_bl(const char *off_path, const char *cfg_path,
                              int min_auto, int span_auto, int max_val,
                              float norm_lux, int last_val, int *out_off, int *out_man) {
    *out_off = (access(off_path, F_OK) == 0);
    *out_man = -1;
    int val = 0;
    if (*out_off) {
        if (read_manual_cfg(cfg_path, 0, max_val, out_man) == 0) *out_man = -1;
        return 0;
    }
    if (read_manual_cfg(cfg_path, 0, max_val, &val)) {
        *out_man = val;
        return val;
    }
    int target = min_auto + (int)lroundf(norm_lux * (float)span_auto);
    return slew_step(last_val, target, 4);
}

static void write_bl_if_changed(const char *path, int val, int *last_val) {
    if (val == *last_val) return;
    FILE *f = fopen(path, "w");
    if (f) {
        fprintf(f, "%d\n", val);
        fclose(f);
        *last_val = val;
    }
}

void apply_brightness(int log_init) {
    static int last_val = -1;
    static int last_rval = -1;
    static int als_inited = 0;
    static float ema_lux = -1.0f;

    pthread_mutex_lock(&g_state.bl_mtx);

    float lux = 0.0f;
    int have_lux = (read_ambient_lux(&lux) == 0);
    if (have_lux) {
        if (!als_inited || ema_lux < 0.0f) {
            ema_lux = lux;
            als_inited = 1;
        } else {
            ema_lux = ema_lux * 0.85f + lux * 0.15f;
        }
    }

    float t = have_lux ? clampf(log1pf(ema_lux) / log1pf(400.0f), 0.0f, 1.0f) : 0.35f;
    int mat_off = 0, mat_man = -1;
    int val = compute_channel_bl(CFG_MATRIX_OFF_PATH, CFG_BL_PATH, 20, 180, 200,
                                 t, last_val, &mat_off, &mat_man);
    int ring_off = 0, ring_man = -1;
    int rval = compute_channel_bl(CFG_RING_OFF_PATH, CFG_RING_BL_PATH, 45, 210, 255,
                                  t, last_rval, &ring_off, &ring_man);

    pthread_mutex_lock(&g_state.mtx);
    int night_on = g_state.night_mode;
    int night_off = g_state.night_matrix_off;
    pthread_mutex_unlock(&g_state.mtx);

    if (night_on) {
        if (night_off) { val = 0; rval = 0; }
        else {
            if (val > 12) val = 12;
            if (rval > 14) rval = 14;
        }
    }
    write_bl_if_changed(BL_PATH, val, &last_val);
    write_bl_if_changed(BL_RING_PATH, rval, &last_rval);

    pthread_mutex_lock(&g_state.mtx);
    g_state.als_lux = have_lux ? ema_lux : -1.0f;
    g_state.fb4_bl = val;
    g_state.fb5_bl = rval;
    g_state.matrix_manual = mat_man;
    g_state.ring_manual = ring_man;
    g_state.matrix_off = mat_off;
    g_state.ring_off = ring_off;
    pthread_mutex_unlock(&g_state.mtx);

    pthread_mutex_unlock(&g_state.bl_mtx);

    if (log_init) {
        if (have_lux) log_msg("ALS ready: lux=%.2f -> fb4=%d fb5=%d", ema_lux, val, rval);
        else log_msg("ALS unavailable, using fb4=%d fb5=%d", val, rval);
    }
}
