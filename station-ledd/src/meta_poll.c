#include <stdio.h>
#include <string.h>
#include <unistd.h>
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

void poll_media_session(void) {
    static char dump[32768];
    if (run_cmd_as_shell("/system/bin/dumpsys", "media_session", NULL, dump, sizeof(dump), 1) != 0) {
        return;
    }

    int found_playing = 0, cur_playing = 0;
    char found_track[256] = "", cur_desc[256] = "";
    char *line = dump;
    while (line && *line) {
        char *nl = strchr(line, '\n');
        if (nl) *nl = '\0';

        if (strstr(line, "package=") != NULL) {
            if (cur_playing && cur_desc[0] && !found_playing) {
                found_playing = 1;
                snprintf(found_track, sizeof(found_track), "%s", cur_desc);
            }
            cur_playing = 0;
            cur_desc[0] = '\0';
        }
        if (strstr(line, "state=PlaybackState {state=3") != NULL) cur_playing = 1;
        char *d = strstr(line, "description=");
        if (d) {
            d += 12;
            if (strncmp(d, "null", 4) != 0 && d[0] != '\0') {
                snprintf(cur_desc, sizeof(cur_desc), "%s", d);
                trim_trailing_null_desc(cur_desc);
            }
        }
        line = nl ? nl + 1 : NULL;
    }
    if (cur_playing && cur_desc[0] && !found_playing) {
        found_playing = 1;
        snprintf(found_track, sizeof(found_track), "%s", cur_desc);
    }
    if (!found_playing && cur_playing) found_playing = 1;

    pthread_mutex_lock(&g_state.mtx);
    g_state.media_playing = found_playing;
    if (found_playing && found_track[0]) snprintf(g_state.track, sizeof(g_state.track), "%s", found_track);
    else if (!found_playing) g_state.track[0] = '\0';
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
    while (g_running) {
        poll_media_session();
        poll_audio_media_active();
        if (boot_ticks < 30) boot_ticks++; /* no Charlotte app on this station */
        if (++ticks >= 60) {
            ticks = 0;
            refresh_utc_offset();
        }
        for (int i = 0; i < 10 && g_running; i++) usleep(100000);
    }
    return NULL;
}
