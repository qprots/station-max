#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include "ledd_alarm.h"
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_meta.h"
#include "ledd_state.h"
#include "ledd_util.h"

void refresh_utc_offset(void) {
    char buf[64];
    if (run_cmd_as_shell("/system/bin/date", "+%z", NULL, buf, sizeof(buf), 0) != 0) return;
    if ((buf[0] == '+' || buf[0] == '-') && strlen(buf) >= 5) {
        int sign = (buf[0] == '-') ? -1 : 1;
        int hh = (buf[1] - '0') * 10 + (buf[2] - '0');
        int mm = (buf[3] - '0') * 10 + (buf[4] - '0');
        int off = sign * (hh * 3600 + mm * 60);
        pthread_mutex_lock(&g_state.mtx);
        g_state.utc_offset_sec = off;
        pthread_mutex_unlock(&g_state.mtx);
    }
}

static void trim_trailing_null_desc(char *s) {
    size_t len = strlen(s);
    while (len > 0 && (s[len - 1] == '\n' || s[len - 1] == '\r' || s[len - 1] == ' ')) {
        s[--len] = '\0';
    }
    for (int k = 0; k < 2; k++) {
        if (len >= 6 && strcmp(s + len - 6, ", null") == 0) {
            len -= 6;
            s[len] = '\0';
        }
    }
    char *comma = strstr(s, ", ");
    if (comma) {
        size_t tail_len = strlen(comma + 2);
        memmove(comma + 3, comma + 2, tail_len + 1);
        comma[0] = ' ';
        comma[1] = '-';
        comma[2] = ' ';
    }
}

static int is_yandex_session_pkg(const char *pkg) {
    return strncmp(pkg, "com.yandex.io.sdk", 17) == 0 ||
           strncmp(pkg, "com.yandex.tv.music", 19) == 0;
}

static void finish_media_session(int playing, int yandex, const char *desc,
                                 int *other_playing, char *other_track,
                                 int *yandex_playing, char *yandex_track) {
    if (!playing) return;
    if (yandex) {
        *yandex_playing = 1;
        if (desc[0] && !yandex_track[0]) {
            snprintf(yandex_track, 256, "%s", desc);
        }
    } else {
        *other_playing = 1;
        if (desc[0] && !other_track[0]) {
            snprintf(other_track, 256, "%s", desc);
        }
    }
}

static void read_now_playing_file(char *out, size_t out_sz) {
    out[0] = '\0';
    FILE *f = fopen(NOW_PLAYING_PATH, "r");
    if (!f) return;
    if (fgets(out, (int)out_sz, f)) {
        size_t len = strlen(out);
        while (len > 0 && (out[len - 1] == '\n' || out[len - 1] == '\r' ||
                           out[len - 1] == ' ' || out[len - 1] == '\t')) {
            out[--len] = '\0';
        }
    }
    fclose(f);
}

void poll_media_session(void) {
    static char dump[32768];
    if (run_cmd_as_shell("/system/bin/dumpsys", "media_session", NULL, dump, sizeof(dump), 1) != 0) {
        return;
    }

    int cur_playing = 0, cur_yandex = 0;
    char cur_desc[256] = "";
    int other_playing = 0, yandex_playing = 0;
    char other_track[256] = "", yandex_track[256] = "";

    char *line = dump;
    while (line && *line) {
        char *nl = strchr(line, '\n');
        if (nl) *nl = '\0';
        const char *trim = line;
        while (*trim == ' ' || *trim == '\t') trim++;

        if (strncmp(trim, "package=", 8) == 0) {
            finish_media_session(cur_playing, cur_yandex, cur_desc,
                                 &other_playing, other_track,
                                 &yandex_playing, yandex_track);
            cur_playing = 0;
            cur_yandex = is_yandex_session_pkg(trim + 8);
            cur_desc[0] = '\0';
        } else if (strstr(trim, "state=PlaybackState {state=3") != NULL) {
            cur_playing = 1;
        } else {
            const char *d = strstr(trim, "description=");
            if (d) {
                d += 12;
                if (strncmp(d, "null", 4) != 0 && d[0] != '\0') {
                    snprintf(cur_desc, sizeof(cur_desc), "%s", d);
                    trim_trailing_null_desc(cur_desc);
                }
            }
        }
        line = nl ? nl + 1 : NULL;
    }
    finish_media_session(cur_playing, cur_yandex, cur_desc,
                         &other_playing, other_track,
                         &yandex_playing, yandex_track);

    char yandex_file[256];
    read_now_playing_file(yandex_file, sizeof(yandex_file));

    char found_track[256] = "";
    if (other_playing && other_track[0]) {
        snprintf(found_track, sizeof(found_track), "%s", other_track);
    } else if (yandex_playing) {
        if (yandex_track[0]) snprintf(found_track, sizeof(found_track), "%s", yandex_track);
        else if (yandex_file[0]) snprintf(found_track, sizeof(found_track), "%s", yandex_file);
    }
    int found_playing = other_playing || yandex_playing;

    pthread_mutex_lock(&g_state.mtx);
    g_state.media_playing = found_playing;
    g_state.media_playing_other = other_playing;
    g_state.media_playing_yandex = yandex_playing;
    if (found_track[0]) snprintf(g_state.track, sizeof(g_state.track), "%s", found_track);
    else g_state.track[0] = '\0';
    pthread_mutex_unlock(&g_state.mtx);
}

static void poll_audio_media_active(void) {
    static char buf[8192];
    if (run_cmd_as_shell("/system/bin/sh", "-c",
                         "/system/bin/dumpsys audio | /system/bin/grep -E 'state:started|usage=USAGE_MEDIA'",
                         buf, sizeof(buf), 1) != 0) {
        pthread_mutex_lock(&g_state.mtx);
        g_state.audio_media_stream = 0;
        pthread_mutex_unlock(&g_state.mtx);
        return;
    }
    int found = 0;
    char *line = buf;
    while (line && *line) {
        char *nl = strchr(line, '\n');
        if (nl) *nl = '\0';
        if (strstr(line, "state:started") != NULL &&
            strstr(line, "usage=USAGE_MEDIA") != NULL &&
            strstr(line, "CONTENT_TYPE_SPEECH") == NULL &&
            strstr(line, "CONTENT_TYPE_SONIFICATION") == NULL) {
            found = 1;
            break;
        }
        line = nl ? nl + 1 : NULL;
    }
    pthread_mutex_lock(&g_state.mtx);
    g_state.audio_media_stream = found;
    pthread_mutex_unlock(&g_state.mtx);
}

void *meta_thread(void *arg) {
    (void)arg;
    int ticks = 0, boot_ticks = 0;
    refresh_utc_offset();
    poll_alice_alarms(now_ms());
    while (g_running) {
        poll_media_session();
        poll_audio_media_active();
        if (boot_ticks < 30) boot_ticks++; /* no Charlotte app on this station */
        if (++ticks >= 60) {
            ticks = 0;
            refresh_utc_offset();
        }
        for (int i = 0; i < 10 && g_running; i++) {
            usleep(100000);
            /* Keep the timer aligned to wall-clock second boundaries and
               detect a new/ringing/cleared timer within ~100 ms. */
            poll_alice_alarms(now_ms());
        }
    }
    return NULL;
}
