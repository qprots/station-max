#include <math.h>
#include <stdio.h>
#include <string.h>
#include "ledd_aquarium.h"
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_flip_clock.h"
#include "ledd_render.h"
#include "ledd_text.h"

static void print_ascii_frame(const char *prefix, const char *title, const MatrixFrame frame) {
    static const char *ramp = " .:-=+*#%@";
    printf("=== %s: %s ===\n", prefix, title);
    for (int y = 0; y < MATRIX_H; y++) {
        for (int x = 0; x < MATRIX_W; x++) {
            int idx = (frame[y][x] * 9) / 255;
            putchar(ramp[idx]);
        }
        putchar('\n');
    }
}

void run_vol_preview(void) {
    static const char *titles[6] = {
        "RUN TO KNOB (VOL 5)",
        "TURN KNOB (VOL 9)",
        "FAST TURN + SWEAT (VOL 15)",
        "SLIP / TUMBLE (VOL 16)",
        "CUTE FLOOR FLOP (VOL 16)",
        "GET UP / HAPPY (VOL 16)"
    };
    for (int k = 0; k < 6; k++) {
        MatrixFrame vf;
        memset(vf, 0, sizeof(vf));
        if (k == 0) {
            draw_vol_knob_and_hud(vf, 5, 202.5f, 0, 0, 1000ULL);
            for (int sx = 2; sx <= 6; sx++) put_px(vf, sx, 13, 26);
            draw_chibi_walk(vf, 4, 0, 0, EYE_OPEN, 2, 1, 1);
            put_px(vf, 0, 12, 85);
        } else if (k == 1) {
            draw_vol_knob_and_hud(vf, 9, 256.5f, 0, 0, 1000ULL);
            draw_chibi_turn_knob(vf, 7, 1, 8, EYE_HAPPY, 2, 0, 0, 1000ULL);
        } else if (k == 2) {
            draw_vol_knob_and_hud(vf, 15, 337.5f, -1, 1, 1000ULL);
            draw_chibi_turn_knob(vf, 7, 0, 9, EYE_WIDE, 3, 1, 1, 1000ULL);
        } else if (k == 3) {
            draw_vol_knob_and_hud(vf, 16, 351.0f, 0, 0, 1000ULL);
            draw_chibi_slip(vf, 7, 1000ULL);
        } else if (k == 4) {
            draw_vol_knob_and_hud(vf, 16, 351.0f, 0, 0, 1150ULL);
            draw_chibi_flop(vf, 1150ULL, 350ULL);
        } else {
            draw_vol_knob_and_hud(vf, 16, 351.0f, 0, 0, 1400ULL);
            draw_chibi_turn_knob(vf, 7, 1, 9, EYE_HAPPY, 3, 0, 1, 1400ULL);
        }
        print_ascii_frame("VOL", titles[k], vf);
    }
}

void run_chibi_preview(void) {
    static const struct {
        const char *name;
        ChibiPoseParams p;
    } poses[9] = {
        { "IDLE / ATTENTIVE",      { 12,  0, CHIBI_POSE_FRONT, 0, ACT_IDLE,  EYE_OPEN,  0, 0, 0, 0, 0, 0, 0, 1000ULL, 0.0f } },
        { "WALK RIGHT (STRIDE)",   { 12,  0, CHIBI_POSE_WALK,  0, ACT_WALK,  EYE_OPEN,  0, 0, 0, 0, 0, 0, 0, 1000ULL, 0.2f } },
        { "WALK RIGHT (PASS BOB)", { 12, -1, CHIBI_POSE_WALK,  0, ACT_WALK,  EYE_OPEN,  0, 0, 0, 1, 1, 0, 0, 1200ULL, 0.5f } },
        { "THINKING + BUBBLE",     { 10,  0, CHIBI_POSE_FRONT, 0, ACT_THINK, EYE_OPEN, -1, 0, 0, 0, 0, 0, 0,  400ULL, 0.4f } },
        { "WAVE HELLO",            { 11,  0, CHIBI_POSE_FRONT, 0, ACT_WAVE,  EYE_HAPPY, 0, 1, 1, 0, 0, 0, 0, 1000ULL, 0.3f } },
        { "HOP + FLOATING HEART",  { 10, -2, CHIBI_POSE_FRONT, 0, ACT_HEART, EYE_HAPPY, 0, 1, 1, 1, 0, 0, 0, 1000ULL, 0.4f } },
        { "DANCE + MUSIC NOTE",    { 10, -1, CHIBI_POSE_FRONT, 0, ACT_DANCE, EYE_HAPPY, 0, 3, 1, 1, 0, 1, 0, 1000ULL, 0.5f } },
        { "TWIRL (BACK VIEW)",     { 12, -1, CHIBI_POSE_BACK,  0, ACT_TWIRL, EYE_HAPPY, 0, 1, 0, 1, 0, 0, 0,  360ULL, 0.4f } },
        { "WINK + SPEAKING",       { 10,  0, CHIBI_POSE_FRONT, 0, ACT_WINK,  EYE_WINK,  0, 3, 1, 0, 0, 0, 0,  480ULL, 0.5f } },
    };
    for (int k = 0; k < 9; k++) {
        MatrixFrame ch;
        memset(ch, 0, sizeof(ch));
        render_chibi_pose(ch, &poses[k].p);
        print_ascii_frame("CHIBI", poses[k].name, ch);
    }
}

void run_aquarium_preview(void) {
    static const uint64_t times_ms[6] = {
        0ULL, 2500ULL, 5000ULL, 8000ULL, 11500ULL, 15000ULL
    };
    AquariumState st;
    memset(&st, 0, sizeof(st));
    aquarium_reset(&st, 0ULL);

    uint64_t cur = 0ULL;
    for (int k = 0; k < 6; k++) {
        uint64_t target = times_ms[k];
        while (cur < target) {
            cur += 50ULL;
            aquarium_step(&st, cur);
        }
        MatrixFrame af;
        memset(af, 0, sizeof(af));
        aquarium_render_scene(af, &st, 13, 45, target);
        char title[48];
        snprintf(title, sizeof(title), "T=%.1fs 13:45", (double)target / 1000.0);
        print_ascii_frame("AQ", title, af);
    }
}

void run_flip_preview(void) {
    static const char *titles[6] = {
        "SITTING ON STOOL (13:29)",
        "STAND UP & STEP (13:29)",
        "FLIP MINUTE CARD (13:29->30)",
        "FLIP HOUR CARD (13:59->14:00)",
        "HAPPY CLAP (:30)",
        "HAPPY CLAP + HEART (:00)"
    };
    for (int k = 0; k < 6; k++) {
        FlipClockState st;
        memset(&st, 0, sizeof(st));
        uint64_t t_ms = 1000ULL;
        int ss = 42;
        if (k == 0) {
            flip_clock_reset(&st, 13, 29, t_ms);
        } else if (k == 1) {
            flip_clock_reset(&st, 13, 29, 0ULL);
            st.phase = FLIP_WALK_TO;
            st.ch_x = 7.5f;
            st.walk_phase = 1.2f;
            t_ms = 400ULL;
            ss = 59;
        } else if (k == 2) {
            flip_clock_reset(&st, 13, 29, 0ULL);
            st.old_mm = 29;
            st.target_mm = 30;
            st.phase = FLIP_MIN;
            st.phase_start_ms = 100ULL;
            st.ch_x = 9.5f;
            t_ms = 450ULL;
            ss = 0;
        } else if (k == 3) {
            flip_clock_reset(&st, 13, 59, 0ULL);
            st.old_hh = 13;
            st.target_hh = 14;
            st.old_mm = 59;
            st.target_mm = 0;
            st.phase = FLIP_HOUR;
            st.phase_start_ms = 100ULL;
            st.ch_x = 9.5f;
            t_ms = 420ULL;
            ss = 0;
        } else if (k == 4) {
            flip_clock_reset(&st, 13, 30, 0ULL);
            st.phase = FLIP_CLAP;
            st.ch_x = 7.0f;
            st.celebrate = 1;
            t_ms = 1080ULL;
            ss = 2;
        } else {
            flip_clock_reset(&st, 14, 0, 0ULL);
            st.phase = FLIP_CLAP;
            st.ch_x = 7.0f;
            st.celebrate = 2;
            t_ms = 1260ULL;
            ss = 2;
        }
        MatrixFrame ff;
        memset(ff, 0, sizeof(ff));
        flip_clock_render_scene(ff, &st, ss, t_ms);
        print_ascii_frame("FLIP", titles[k], ff);
    }
}

void run_vis_preview(void) {
    static const struct {
        VisualizerMode mode;
        const char *name;
    } modes[5] = {
        { VIS_BARS,      "BARS" },
        { VIS_DOTS,      "DOTS" },
        { VIS_MIRROR,    "MIRROR" },
        { VIS_WAVE,      "WAVE" },
        { VIS_CHARLOTTE, "CHARLOTTE DANCE" }
    };
    for (int m = 0; m < 5; m++) {
        int frames = (modes[m].mode == VIS_CHARLOTTE) ? 4 : 2;
        for (int k = 0; k < frames; k++) {
            uint64_t t_ms = (uint64_t)(k * 170);
            MatrixFrame vf;
            memset(vf, 0, sizeof(vf));
            float bands[MATRIX_W], peaks[MATRIX_W];
            float tf = (float)t_ms * 0.006f;
            for (int x = 0; x < MATRIX_W; x++) {
                float env = 0.55f + 0.45f * cosf(((float)x - 4.0f) * 0.11f);
                float v = 0.12f + 0.78f * fabsf(sinf(tf + (float)x * 0.34f)) * env;
                if (x < 5) v = fmaxf(v, 0.55f + 0.35f * fabsf(sinf(tf * 1.7f)));
                bands[x] = fminf(1.0f, v);
                peaks[x] = fminf(1.0f, bands[x] + 0.12f);
            }
            render_visualizer(vf, "TEST TRACK - ARTIST", modes[m].mode, bands, peaks, t_ms);
            char title[48];
            snprintf(title, sizeof(title), "%s t=%llums", modes[m].name, (unsigned long long)t_ms);
            print_ascii_frame("VIS", title, vf);
        }
    }
}

void run_weather_preview(void) {
    static const struct {
        const char *name;
        int temp;
        int code;
        int day;
    } cases[] = {
        { "CLEAR DAY +3",    3,   0,  1 },
        { "CLEAR NIGHT -3", -3,   0,  0 },
        { "PARTLY CLOUDY",   5,   2,  1 },
        { "OVERCAST -3",    -3,   3,  0 },
        { "RAIN +7",         7,  63,  1 },
        { "SNOW -8",        -8,  73,  1 },
        { "THUNDER +18",    18,  95,  1 },
        { "FOG +2",          2,  45,  1 },
    };
    for (size_t c = 0; c < sizeof(cases) / sizeof(cases[0]); c++) {
        for (int k = 0; k < 2; k++) {
            uint64_t t_ms = (uint64_t)k * 650ULL;
            MatrixFrame f;
            memset(f, 0, sizeof(f));
            render_weather_matrix(f, cases[c].temp, cases[c].code, cases[c].day, t_ms);
            char title[64];
            snprintf(title, sizeof(title), "%s t=%llums", cases[c].name, (unsigned long long)t_ms);
            print_ascii_frame("WTH", title, f);
        }
    }
}
