#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
#include "ledd_aquarium.h"
#include "ledd_audio.h"
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_display.h"
#include "ledd_flip_clock.h"
#include "ledd_http.h"
#include "ledd_input.h"
#include "ledd_meta.h"
#include "ledd_render.h"
#include "ledd_state.h"
#include "ledd_util.h"

typedef struct {
    pthread_t audio, meta, vol, wheel, alice_state, api;
} DaemonThreads;

static void parse_cli_args(int argc, char **argv, CliOptions *opt) {
    memset(opt, 0, sizeof(*opt));
    for (int i = 1; i < argc; i++) {
        if (strcmp(argv[i], "--demo") == 0 && i + 1 < argc) {
            long ds = strtol(argv[++i], NULL, 10);
            opt->demo_sec = (ds > 0 && ds <= 3600) ? (int)ds : 10;
        } else if (strcmp(argv[i], "--vol-demo") == 0) {
            opt->vol_demo = 1;
            opt->demo_sec = 7;
        } else if (strcmp(argv[i], "--charlotte-demo") == 0) {
            opt->ch_demo = 1;
            opt->demo_sec = 14;
        } else if (strcmp(argv[i], "--preview") == 0) {
            opt->preview = 1;
        } else if (strcmp(argv[i], "--vol-preview") == 0) {
            opt->vol_preview = 1;
        } else if (strcmp(argv[i], "--aquarium-preview") == 0) {
            opt->aquarium_preview = 1;
        } else if (strcmp(argv[i], "--aquarium-demo") == 0) {
            opt->aquarium_demo = 1;
            opt->demo_sec = 14;
        } else if (strcmp(argv[i], "--flip-preview") == 0) {
            opt->flip_preview = 1;
        } else if (strcmp(argv[i], "--flip-demo") == 0) {
            opt->flip_demo = 1;
            opt->demo_sec = 12;
        } else if (strcmp(argv[i], "--vis-preview") == 0) {
            opt->vis_preview = 1;
        } else if (strcmp(argv[i], "--weather-preview") == 0) {
            opt->weather_preview = 1;
        }
    }
}

static void start_daemons(DaemonThreads *th) {
    pthread_attr_t attr;
    pthread_attr_init(&attr);
    pthread_attr_setstacksize(&attr, 256 * 1024);
    pthread_create(&th->audio,  &attr, audio_thread, NULL);
    pthread_create(&th->meta,   &attr, meta_thread, NULL);
    // In Charlotte mode stock Alice is denied fb4/fb5 and does not open the
    // rotary-volume evdev, so station-ledd must handle the physical wheel.
    // In Alice mode station-ledd is stopped and stock Alice owns event2 again.
    // Top Alice button / mic mute threads stay disabled to avoid grabbing them.
    pthread_create(&th->wheel,  &attr, wheel_thread, NULL);
    pthread_create(&th->alice_state, &attr, alice_state_thread, NULL);
    pthread_create(&th->vol,    &attr, vol_thread, NULL);
    pthread_create(&th->api,    &attr, http_api_thread, NULL);
    pthread_attr_destroy(&attr);
}

static void join_daemons(const DaemonThreads *th) {
    pthread_join(th->audio,  NULL);
    pthread_join(th->meta,   NULL);
    pthread_join(th->wheel,  NULL);
    pthread_join(th->alice_state, NULL);
    pthread_join(th->vol,    NULL);
    pthread_join(th->api,    NULL);
}

int main(int argc, char **argv) {
    CliOptions opt;
    parse_cli_args(argc, argv, &opt);
    if (opt.vol_preview)      { run_vol_preview(); return 0; }
    if (opt.preview)          { run_chibi_preview(); return 0; }
    if (opt.aquarium_preview) { run_aquarium_preview(); return 0; }
    if (opt.flip_preview)     { run_flip_preview(); return 0; }
    if (opt.vis_preview)      { run_vis_preview(); return 0; }
    if (opt.weather_preview)  { run_weather_preview(); return 0; }

    signal(SIGTERM, on_sig);
    signal(SIGINT, on_sig);
    signal(SIGPIPE, SIG_IGN);
    mkdir(CFG_DIR, 0755);
    state_init();
    log_open(opt.demo_sec ? 1 : 0);
    log_msg("station-ledd starting (demo=%d)", opt.demo_sec);
    if (!opt.demo_sec) {
        FILE *pf = fopen(PID_PATH, "w");
        if (pf) { fprintf(pf, "%d\n", (int)getpid()); fclose(pf); }
    }

    FbDevices dev;
    if (fb_open_all(&dev) != 0) { log_close(); return 1; }
    init_light_sensor();
    apply_brightness(1);

    DaemonThreads th;
    if (!opt.demo_sec) start_daemons(&th);
    else refresh_utc_offset();

    BlendState b = { (opt.demo_sec && !opt.vol_demo && !opt.ch_demo && !opt.aquarium_demo && !opt.flip_demo) ? 1.0f : 0.0f,
                     opt.vol_demo ? 1.0f : 0.0f, 0.0f, opt.ch_demo ? 1.0f : 0.0f, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f };
    float hue_phase = 0.0f;
    uint64_t start_ms = now_ms(), last_bounce = 0;
    uint32_t demo_seq = 0;
    int last_mode = -1, bl_tick = 0, last_lvl = -1;

    while (g_running) {
        uint64_t t_ms = now_ms();
        if (opt.demo_sec && (t_ms - start_ms) >= (uint64_t)opt.demo_sec * 1000ULL) break;

        RenderSnapshot s;
        if (opt.demo_sec) {
            update_demo_snapshot(&opt, t_ms, start_ms, &demo_seq, &last_lvl, &last_bounce, &s);
        } else {
            state_take_snapshot(t_ms, vol_chibi_is_busy(), &s);
            apply_live_overrides(&s, t_ms);
            if (++bl_tick >= 15) { bl_tick = 0; apply_brightness(0); }
        }
        if (s.active != last_mode) {
            last_mode = s.active;
            log_msg("mode -> %s (track='%s')", s.active ? "VISUALIZER" : "CLOCK", s.track);
        }

        step_blends(&b, &s);
        MatrixFrame out;
        compose_matrix(out, &s, &b, t_ms);
        fb_present_matrix(&dev, out);

        if (dev.ring_fd >= 0) {
            float bass = 0.0f;
            for (int i = 0; i < 4; i++) bass += s.bands[i];
            hue_phase += 0.025f + 0.065f * (bass * 0.25f);
            RingFrame ring;
            compose_ring(ring, &s, &b, hue_phase, t_ms);
            fb_present_ring(&dev, ring);
        }
        usleep(FRAME_SLEEP_US);
    }

    if (!opt.demo_sec) { join_daemons(&th); unlink(PID_PATH); }
    fb_close_all(&dev);
    log_msg("station-ledd stopped");
    log_close();
    return 0;
}
