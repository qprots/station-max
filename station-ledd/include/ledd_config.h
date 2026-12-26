#ifndef LEDD_CONFIG_H
#define LEDD_CONFIG_H

#define MATRIX_W 25
#define MATRIX_H 16
#define RING_N 24

#define FB_DEV "/dev/graphics/fb4"
#define FB_RING_DEV "/dev/graphics/fb5"
#define BL_PATH "/sys/class/backlight/fb4/brightness"
#define BL_RING_PATH "/sys/class/backlight/fb5/brightness"

#define CFG_DIR "/data/adb/ledd"
#define CFG_BL_PATH "/data/adb/ledd/brightness"
#define CFG_RING_BL_PATH "/data/adb/ledd/ring_brightness"
#define CFG_MATRIX_OFF_PATH "/data/adb/ledd/matrix_off"
#define CFG_RING_OFF_PATH "/data/adb/ledd/ring_off"
#define CFG_CLOCK_MODE_PATH "/data/adb/ledd/clock_mode"
#define CFG_VIS_MODE_PATH "/data/adb/ledd/vis_mode"
#define CFG_YANDEX_VIS_PATH "/data/adb/ledd/yandex_vis"
#define CFG_WEATHER_PERIODIC_PATH "/data/adb/ledd/weather_periodic"
#define CFG_WEATHER_PERIOD_PATH "/data/adb/ledd/weather_period"
#define CFG_WEATHER_DURATION_PATH "/data/adb/ledd/weather_duration"
#define NOW_PLAYING_PATH "/data/adb/ledd/now_playing"
#define ALICE_STATE_PATH "/data/adb/ledd/alice_state"
#define PID_PATH "/data/adb/ledd/ledd.pid"
#define LOG_PATH "/data/adb/ledd/ledd.log"

#define ALS_EN_PATH "/sys/bus/iio/devices/iio:device0/in_intensity_en"
#define ALS_GAIN_PATH "/sys/bus/iio/devices/iio:device0/in_intensity_hardwaregain"
#define ALS_LUX_PATH "/sys/bus/iio/devices/iio:device0/in_intensity_input"

#define PCM_DEV "/dev/snd/pcmC1D1c"
#define BTN_DEV "/dev/input/event0"
#define WHEEL_DEV "/dev/input/event2"

#define ROOMCAL_BIN "/data/adb/bin/station-roomcal"
#define ROOMCAL_DIR "/data/adb/roomcal"
#define ROOMCAL_CUSTOM_PATH "/data/adb/roomcal/custom_peq.json"

#define WG_CONF_DIR "/data/data/com.wireguard.android/files"
#define WG_SOCK_DIR "/data/data/com.wireguard.android/cache/wireguard"
#define WG_PREFS_PATH "/data/data/com.wireguard.android/files/datastore/settings.preferences_pb"

#define LEDD_API_PORT 8766
#define CHARLOTTE_PORT 8765

#define VOL_STEPS 20
#define FFT_N 512
#define SAMPLE_RATE 48000
#define PI_F 3.14159265358979323846f

#define FRAME_SLEEP_US 33000U
#define HTTP_BUF_SIZE 16384
#define HTTP_SND_TIMEOUT_S 25
#define ROOMCAL_RESP_SIZE 12288

#endif /* LEDD_CONFIG_H */
