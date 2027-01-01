#include <errno.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>
#include "ledd_alarm.h"
#include "ledd_config.h"
#include "ledd_state.h"
#include "ledd_util.h"

/*
 * Stock Alice (com.yandex.io.sdk) keeps active alarms/timers in
 * /data/data/com.yandex.io.sdk/files/data/alarms.dat as a small protobuf:
 *   message Alarms { repeated Alarm alarms = 4; }
 *   message Alarm {
 *     string id = 1;
 *     uint64 start_unix = 2;   // epoch seconds when the timer was started
 *     uint64 duration_a = 3;   // duration in seconds
 *     uint64 duration_b = 4;   // duration in seconds
 *     uint64 start_copy = 9;   // epoch seconds (same value as field 2)
 *   }
 * The app writes it atomically and truncates it when a timer is dismissed.
 * We derive the remaining time from the wall clock so the LED countdown is
 * independent of the app's own render loop.
 */

#define ALICE_ALARMS_PATH "/data/data/com.yandex.io.sdk/files/data/alarms.dat"
#define ALARMS_BUF_SIZE 65536
#define TIMER_RING_GRACE_MS (180LL * 1000LL)
#define TIMER_MAX_DURATION_SEC (7 * 86400)

enum {
    ALARM_FILE_NONE = 0,
    ALARM_FILE_ACTIVE = 1,
    ALARM_FILE_RINGING = 2
};

typedef struct {
    int state;
    int remaining_sec;     /* active: seconds left (ceil); ringing: seconds since fire */
    int64_t remaining_ms;  /* active: ms left; ringing: ms since fire */
    int total_sec;
    char id[80];
} AlarmFileInfo;

static int read_varint(const uint8_t *buf, size_t len, size_t *pos, uint64_t *out) {
    uint64_t v = 0;
    int shift = 0;
    for (int i = 0; i < 10 && *pos < len; i++) {
        uint8_t b = buf[(*pos)++];
        if (shift < 64) v |= (uint64_t)(b & 0x7fU) << shift;
        if ((b & 0x80U) == 0) {
            *out = v;
            return 1;
        }
        shift += 7;
    }
    return 0;
}

static int skip_field(const uint8_t *buf, size_t len, size_t *pos, int wire) {
    uint64_t n = 0;
    switch (wire) {
        case 0:
            return read_varint(buf, len, pos, &n);
        case 1:
            if (*pos + 8 > len) return 0;
            *pos += 8;
            return 1;
        case 2:
            if (!read_varint(buf, len, pos, &n)) return 0;
            if (n > len - *pos) return 0;
            *pos += (size_t)n;
            return 1;
        case 5:
            if (*pos + 4 > len) return 0;
            *pos += 4;
            return 1;
        default:
            return 0;
    }
}

static void parse_alarm_entry(const uint8_t *buf, size_t len, int64_t now_ms,
                              AlarmFileInfo *best_active, AlarmFileInfo *best_ringing) {
    uint64_t start = 0, dur3 = 0, dur4 = 0, start2 = 0;
    int have_start = 0;
    char id[80] = "";
    size_t pos = 0;
    while (pos < len) {
        uint64_t tag = 0;
        if (!read_varint(buf, len, &pos, &tag)) return;
        int field = (int)(tag >> 3);
        int wire = (int)(tag & 7);
        if (field == 1 && wire == 2) {
            uint64_t n = 0;
            if (!read_varint(buf, len, &pos, &n) || n > len - pos) return;
            size_t copy = (n < sizeof(id) - 1) ? (size_t)n : sizeof(id) - 1;
            memcpy(id, buf + pos, copy);
            id[copy] = '\0';
            pos += (size_t)n;
        } else if ((field == 2 || field == 3 || field == 4 || field == 9) && wire == 0) {
            uint64_t v = 0;
            if (!read_varint(buf, len, &pos, &v)) return;
            if (field == 2) { start = v; have_start = 1; }
            else if (field == 3) dur3 = v;
            else if (field == 4) dur4 = v;
            else start2 = v;
        } else if (!skip_field(buf, len, &pos, wire)) {
            return;
        }
    }
    uint64_t duration = dur4 ? dur4 : dur3;
    if (dur3 > duration) duration = dur3;
    if (duration == 0 || duration > TIMER_MAX_DURATION_SEC) return;
    uint64_t base = have_start ? start : start2;
    if (base == 0) return;
    int64_t fire_ms = (int64_t)((base + duration) * 1000ULL);
    int64_t rem_ms = fire_ms - now_ms;
    if (rem_ms > 0) {
        if (best_active->state != ALARM_FILE_ACTIVE || rem_ms < best_active->remaining_ms) {
            best_active->state = ALARM_FILE_ACTIVE;
            best_active->remaining_ms = rem_ms;
            best_active->remaining_sec = (int)((rem_ms + 999LL) / 1000LL);
            best_active->total_sec = (int)duration;
            snprintf(best_active->id, sizeof(best_active->id), "%s", id);
        }
    } else {
        int64_t age_ms = -rem_ms;
        if (age_ms <= TIMER_RING_GRACE_MS &&
            (best_ringing->state != ALARM_FILE_RINGING || age_ms < best_ringing->remaining_ms)) {
            best_ringing->state = ALARM_FILE_RINGING;
            best_ringing->remaining_ms = age_ms;
            best_ringing->remaining_sec = (int)(age_ms / 1000LL);
            best_ringing->total_sec = (int)duration;
            snprintf(best_ringing->id, sizeof(best_ringing->id), "%s", id);
        }
    }
}

static int parse_alarm_file(const uint8_t *buf, size_t len, int64_t now_ms,
                            AlarmFileInfo *out) {
    memset(out, 0, sizeof(*out));
    out->state = ALARM_FILE_NONE;
    if (len == 0) return 0;

    AlarmFileInfo active, ringing;
    memset(&active, 0, sizeof(active));
    memset(&ringing, 0, sizeof(ringing));
    active.state = ALARM_FILE_NONE;
    active.remaining_ms = 0x7fffffffffffffffLL;
    ringing.state = ALARM_FILE_NONE;
    ringing.remaining_ms = 0x7fffffffffffffffLL;

    int entries = 0;
    size_t pos = 0;
    while (pos < len) {
        uint64_t tag = 0;
        if (!read_varint(buf, len, &pos, &tag)) return -1;
        int field = (int)(tag >> 3);
        int wire = (int)(tag & 7);
        if (field == 4 && wire == 2) {
            uint64_t n = 0;
            if (!read_varint(buf, len, &pos, &n) || n > len - pos) return -1;
            parse_alarm_entry(buf + pos, (size_t)n, now_ms, &active, &ringing);
            pos += (size_t)n;
            entries++;
        } else if (!skip_field(buf, len, &pos, wire)) {
            return -1;
        }
    }
    if (entries == 0) return -1;
    if (ringing.state == ALARM_FILE_RINGING) *out = ringing;
    else if (active.state == ALARM_FILE_ACTIVE) *out = active;
    return 0;
}

static int64_t realtime_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_REALTIME, &ts);
    return (int64_t)ts.tv_sec * 1000LL + (int64_t)(ts.tv_nsec / 1000000L);
}

void poll_alice_alarms(uint64_t t_ms) {
    static int last_file_state = -1;
    static char last_file_id[80] = "";
    static int logged_invalid = 0;

    uint8_t buf[ALARMS_BUF_SIZE];
    size_t len = 0;
    FILE *f = fopen(ALICE_ALARMS_PATH, "rb");
    if (!f) {
        if (errno != ENOENT) {
            if (!logged_invalid) {
                log_msg("alice timer file open failed: %s", strerror(errno));
                logged_invalid = 1;
            }
            return;
        }
    } else {
        len = fread(buf, 1, sizeof(buf), f);
        int read_err = ferror(f);
        fclose(f);
        if (read_err) {
            if (!logged_invalid) {
                log_msg("alice timer file read failed");
                logged_invalid = 1;
            }
            return;
        }
    }
    logged_invalid = 0;

    int64_t now_wall_ms = realtime_ms();
    AlarmFileInfo info;
    if (parse_alarm_file(buf, len, now_wall_ms, &info) != 0) {
        if (!logged_invalid) {
            log_msg("alice timer file ignored: invalid protobuf (%zu bytes)", len);
            logged_invalid = 1;
        }
        return;
    }

    pthread_mutex_lock(&g_state.mtx);
    int prev_owned = g_state.timer_file_owned;
    if (info.state == ALARM_FILE_ACTIVE) {
        g_state.timer_active = 1;
        g_state.timer_ringing = 0;
        g_state.timer_kind = 0;
        g_state.timer_total_sec = info.total_sec;
        g_state.timer_rem_sec = info.remaining_sec;
        /* Anchor the countdown to the wall-clock second boundary so the
           state snapshot decrements exactly when the real second changes,
           regardless of poll jitter (otherwise seconds jump/stick). */
        int phase_ms = (int)(now_wall_ms % 1000LL);
        if (phase_ms < 0) phase_ms += 1000;
        uint64_t sync_ms = (t_ms >= (uint64_t)phase_ms) ? (t_ms - (uint64_t)phase_ms) : 0;
        g_state.timer_sync_ms = sync_ms;
        g_state.timer_peek_until_ms = 0;
        g_state.timer_file_owned = 1;
    } else if (info.state == ALARM_FILE_RINGING) {
        g_state.timer_active = 1;
        g_state.timer_ringing = 1;
        g_state.timer_kind = 0;
        g_state.timer_total_sec = info.total_sec;
        g_state.timer_rem_sec = 0;
        g_state.timer_sync_ms = t_ms;
        g_state.timer_peek_until_ms = 0;
        g_state.timer_file_owned = 1;
    } else if (prev_owned) {
        g_state.timer_active = 0;
        g_state.timer_ringing = 0;
        g_state.timer_rem_sec = 0;
        g_state.timer_total_sec = 0;
        g_state.timer_sync_ms = 0;
        g_state.timer_peek_until_ms = 0;
        g_state.timer_file_owned = 0;
    }
    pthread_mutex_unlock(&g_state.mtx);

    if (info.state == ALARM_FILE_ACTIVE) {
        if (last_file_state != ALARM_FILE_ACTIVE || !prev_owned || strcmp(last_file_id, info.id) != 0) {
            log_msg("alice timer -> active id=%s rem=%ds total=%ds",
                    info.id, info.remaining_sec, info.total_sec);
        }
        last_file_state = ALARM_FILE_ACTIVE;
        snprintf(last_file_id, sizeof(last_file_id), "%s", info.id);
    } else if (info.state == ALARM_FILE_RINGING) {
        if (last_file_state != ALARM_FILE_RINGING || strcmp(last_file_id, info.id) != 0) {
            log_msg("alice timer -> ringing id=%s age=%ds", info.id, info.remaining_sec);
        }
        last_file_state = ALARM_FILE_RINGING;
        snprintf(last_file_id, sizeof(last_file_id), "%s", info.id);
    } else {
        if (last_file_state == ALARM_FILE_ACTIVE || last_file_state == ALARM_FILE_RINGING) {
            if (prev_owned) log_msg("alice timer -> cleared");
        } else if (prev_owned) {
            log_msg("alice timer -> cleared");
        }
        last_file_state = ALARM_FILE_NONE;
        last_file_id[0] = '\0';
    }
}
