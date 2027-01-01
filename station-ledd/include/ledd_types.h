#ifndef LEDD_TYPES_H
#define LEDD_TYPES_H

#include <pthread.h>
#include <stddef.h>
#include <stdint.h>
#include "ledd_chibi_types.h"
#include "ledd_config.h"

typedef uint8_t MatrixFrame[MATRIX_H][MATRIX_W];
typedef uint8_t RingFrame[RING_N][3];

typedef enum {
    CH_OFFLINE = 0,
    CH_IDLE = 1,
    CH_WAKE = 2,
    CH_CONNECTING = 3,
    CH_LISTENING = 4,
    CH_SPEAKING = 5
} CharlotteState;

typedef enum {
    DEMO_NONE = 0,
    DEMO_VOLUME = 1,
    DEMO_LISTEN = 2,
    DEMO_THINK = 3,
    DEMO_SPEAK = 4,
    DEMO_BLUETOOTH = 5,
    DEMO_CALIBRATE = 6,
    DEMO_AQUARIUM = 7,
    DEMO_FLIP_CLOCK = 8,
    DEMO_WEATHER = 9
} DemoMode;

typedef enum {
    CLOCK_CLASSIC = 0,
    CLOCK_AQUARIUM = 1,
    CLOCK_CHARLOTTE = 2,
    CLOCK_WEATHER = 3
} ClockMode;

typedef enum {
    VIS_BARS = 0,
    VIS_DOTS = 1,
    VIS_MIRROR = 2,
    VIS_WAVE = 3,
    VIS_CHARLOTTE = 4
} VisualizerMode;

typedef enum {
    BT_OV_NONE = 0,
    BT_OV_PAIRING = 1,
    BT_OV_CONNECTED = 2,
    BT_OV_DISCONNECTED = 3,
    BT_OV_IDLE_PAIRING = 4
} BtOverlayKind;

typedef struct {
    uint32_t cp;
    uint8_t w;
    uint8_t rows[5]; /* bit (w-1) is leftmost pixel */
} Glyph;

typedef struct {
    pthread_mutex_t mtx;
    pthread_mutex_t bl_mtx;
    float bands[MATRIX_W];
    float peaks[MATRIX_W];
    uint64_t last_audio_ms;
    int audio_media_stream;
    int audio_sustained;
    int media_playing;
    int media_playing_other;
    int media_playing_yandex;
    int yandex_vis;
    char track[256];
    int utc_offset_sec;
    int vol_level;
    int vol_pre_mute;
    int vol_android;
    int vol_dirty;
    uint64_t vol_apply_after_ms;
    uint64_t last_set_ms;
    uint64_t vol_overlay_until_ms;
    uint64_t vol_bounce_ms;
    int vol_dir;
    uint32_t vol_event_seq;
    int vol_event_delta;
    int mic_muted;
    uint64_t mic_overlay_until_ms;
    CharlotteState charlotte_state;
    int charlotte_btn_req;
    int mic_mute_req;
    float als_lux;
    float audio_rms;
    int fb4_bl;
    int fb5_bl;
    int matrix_manual;
    int ring_manual;
    int matrix_off;
    int ring_off;
    ClockMode clock_mode;
    VisualizerMode visualizer_mode;
    DemoMode api_demo_mode;
    uint64_t api_demo_until_ms;
    int bt_pairing;
    int bt_connected;
    char bt_device[128];
    BtOverlayKind bt_overlay_kind;
    uint64_t bt_overlay_until_ms;
    int timer_active;
    int timer_ringing;
    int timer_kind;         /* 0=timer, 1=alarm, 2=sleep */
    int timer_total_sec;
    int timer_rem_sec;
    uint64_t timer_sync_ms;
    uint64_t timer_peek_until_ms;
    int timer_file_owned;   /* 1 = timer state comes from stock io.sdk alarms.dat */
    int night_mode;
    int night_matrix_off;
    int weather_valid;
    int weather_temp;
    int weather_code;
    int weather_is_day;
    int weather_periodic;
    int weather_period_sec;
    int weather_duration_sec;
    uint64_t weather_period_anchor_ms;
    uint64_t weather_peek_until_ms;
    char notify_text[128];
    uint64_t notify_start_ms;
    uint64_t notify_until_ms;
    uint8_t canvas_grid[MATRIX_H][MATRIX_W];
    uint64_t canvas_until_ms;
    uint8_t ring_flash_rgb[3];
    uint64_t ring_flash_until_ms;
    int sunrise_pct;
} LeddState;

typedef struct {
    int utc_offset_sec;
    int hh, mm, ss;
    float bands[MATRIX_W];
    float peaks[MATRIX_W];
    char track[256];
    int active;
    int vol_lvl;
    int vol_show;
    uint64_t vol_bounce;
    int vol_dir;
    uint32_t vol_seq;
    int vol_delta;
    int mic_muted;
    int mic_show;
    CharlotteState ch_state;
    int bt_pairing;
    int bt_connected;
    BtOverlayKind bt_kind;
    int cal_show;
    ClockMode clock_mode;
    VisualizerMode visualizer_mode;
    DemoMode api_demo;
    char bt_dev[128];
    int timer_active;
    int timer_ringing;
    int timer_kind;
    int timer_total_sec;
    int timer_rem_sec;
    int timer_show;
    int weather_valid;
    int weather_temp;
    int weather_code;
    int weather_is_day;
    int weather_show;
    char notify_text[128];
    int notify_show;
    uint64_t notify_start_ms;
    uint8_t canvas_grid[MATRIX_H][MATRIX_W];
    int canvas_show;
    uint8_t ring_flash_rgb[3];
    int ring_flash_show;
    int sunrise_pct;
} RenderSnapshot;

typedef struct {
    float media;
    float vol;
    float mic;
    float ch;
    float bt;
    float cal;
    float timer;
    float weather;
    float notify;
} BlendState;

typedef struct {
    int demo_sec;
    int vol_demo;
    int ch_demo;
    int preview;
    int vol_preview;
    int aquarium_preview;
    int aquarium_demo;
    int flip_preview;
    int flip_demo;
    int vis_preview;
    int weather_preview;
} CliOptions;

#endif /* LEDD_TYPES_H */
