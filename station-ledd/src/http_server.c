#define _GNU_SOURCE
#include <arpa/inet.h>
#include <errno.h>
#include <netinet/in.h>
#include <poll.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_http.h"
#include "ledd_json.h"
#include "ledd_state.h"
#include "ledd_util.h"

static void write_all(int fd, const char *p, size_t len) {
    size_t off = 0;
    while (off < len) {
        ssize_t w = write(fd, p + off, len - off);
        if (w > 0) off += (size_t)w;
        else if (w < 0 && errno == EINTR) continue;
        else break;
    }
}

void send_http_json(int fd, int status, const char *status_text, const char *body) {
    if (!body) body = "{}";
    char hdr[256];
    size_t blen = strlen(body);
    int hlen = snprintf(hdr, sizeof(hdr),
        "HTTP/1.1 %d %s\r\n"
        "Content-Type: application/json; charset=utf-8\r\n"
        "Content-Length: %zu\r\n"
        "Cache-Control: no-store\r\n"
        "Connection: close\r\n\r\n",
        status, status_text, blen);
    if (hlen <= 0) return;
    if ((size_t)hlen >= sizeof(hdr)) hlen = (int)sizeof(hdr) - 1;
    write_all(fd, hdr, (size_t)hlen);
    if (blen > 0) write_all(fd, body, blen);
}

void handle_http_status(int cfd) {
    int vol, mic_muted, fb4, fb5, mat_man, ring_man, mat_off, ring_off, media_playing;
    int media_playing_other, media_playing_yandex, yandex_vis;
    int bt_pair, bt_conn, audio_sustained, audio_media_stream;
    int weather_periodic, weather_period_sec, weather_duration_sec;
    int timer_active, timer_ringing, timer_kind, timer_total_sec, timer_rem_sec;
    uint64_t timer_sync_ms;
    uint64_t last_audio_ms;
    float audio_rms;
    CharlotteState ch_state;
    ClockMode clock_mode;
    VisualizerMode visualizer_mode;
    float lux;
    char track[256], track_esc[512];
    char bt_dev[128], bt_dev_esc[256];

    uint64_t now_t = now_ms();
    pthread_mutex_lock(&g_state.mtx);
    vol = g_state.vol_level;
    mic_muted = g_state.mic_muted;
    fb4 = g_state.fb4_bl;
    fb5 = g_state.fb5_bl;
    mat_man = g_state.matrix_manual;
    ring_man = g_state.ring_manual;
    mat_off = g_state.matrix_off;
    ring_off = g_state.ring_off;
    lux = g_state.als_lux;
    ch_state = g_state.charlotte_state;
    clock_mode = g_state.clock_mode;
    visualizer_mode = g_state.visualizer_mode;
    media_playing = g_state.media_playing;
    media_playing_other = g_state.media_playing_other;
    media_playing_yandex = g_state.media_playing_yandex;
    yandex_vis = g_state.yandex_vis;
    weather_periodic = g_state.weather_periodic;
    weather_period_sec = g_state.weather_period_sec;
    weather_duration_sec = g_state.weather_duration_sec;
    audio_sustained = g_state.audio_sustained;
    audio_media_stream = g_state.audio_media_stream;
    last_audio_ms = g_state.last_audio_ms;
    audio_rms = g_state.audio_rms;
    bt_pair = g_state.bt_pairing;
    bt_conn = g_state.bt_connected;
    timer_active = g_state.timer_active;
    timer_ringing = g_state.timer_ringing;
    timer_kind = g_state.timer_kind;
    timer_total_sec = g_state.timer_total_sec;
    timer_rem_sec = g_state.timer_rem_sec;
    timer_sync_ms = g_state.timer_sync_ms;
    snprintf(track, sizeof(track), "%s", g_state.track);
    snprintf(bt_dev, sizeof(bt_dev), "%s", g_state.bt_device);
    pthread_mutex_unlock(&g_state.mtx);

    json_escape_str(track, track_esc, sizeof(track_esc));
    json_escape_str(bt_dev, bt_dev_esc, sizeof(bt_dev_esc));

    if (timer_active && timer_sync_ms > 0 && now_t > timer_sync_ms) {
        int elapsed = (int)((now_t - timer_sync_ms) / 1000ULL);
        timer_rem_sec = (elapsed < timer_rem_sec) ? (timer_rem_sec - elapsed) : 0;
    }
    int audio_live = (last_audio_ms > 0) && ((now_t - last_audio_ms) < 1500ULL);
    int vu_active = media_playing || audio_media_stream || audio_sustained || audio_live;
    char resp[3072];
    snprintf(resp, sizeof(resp),
        "{\"ok\":true,\"vol\":%d,\"volMax\":%d,\"micMuted\":%s,\"mediaPlaying\":%s,"
        "\"vuActive\":%s,\"audioRms\":%.4f,\"audioSustained\":%s,\"audioMediaStream\":%s,"
        "\"track\":\"%s\",\"alsLux\":%.2f,"
        "\"matrixAuto\":%s,\"matrixBrightness\":%d,\"matrixManual\":%d,\"matrixEnabled\":%s,"
        "\"ringAuto\":%s,\"ringBrightness\":%d,\"ringManual\":%d,\"ringEnabled\":%s,"
        "\"clockMode\":\"%s\",\"visualizerMode\":\"%s\","
        "\"charlotteState\":\"%s\","
        "\"btPairing\":%s,\"btConnected\":%s,\"btDevice\":\"%s\","
        "\"yandexVis\":%s,\"mediaPlayingYandex\":%s,\"mediaPlayingOther\":%s,"
        "\"weatherPeriodic\":%s,\"weatherPeriodSec\":%d,\"weatherDurationSec\":%d,"
        "\"timerActive\":%s,\"timerRinging\":%s,\"timerKind\":%d,"
        "\"timerRemSec\":%d,\"timerTotalSec\":%d}",
        vol, VOL_STEPS, mic_muted ? "true" : "false", media_playing ? "true" : "false",
        vu_active ? "true" : "false", (double)audio_rms,
        audio_sustained ? "true" : "false", audio_media_stream ? "true" : "false",
        track_esc, lux,
        (mat_man < 0) ? "true" : "false", fb4, mat_man, mat_off ? "false" : "true",
        (ring_man < 0) ? "true" : "false", fb5, ring_man, ring_off ? "false" : "true",
        clock_mode_name(clock_mode), visualizer_mode_name(visualizer_mode),
        charlotte_state_name(ch_state),
        bt_pair ? "true" : "false", bt_conn ? "true" : "false", bt_dev_esc,
        yandex_vis ? "true" : "false", media_playing_yandex ? "true" : "false",
        media_playing_other ? "true" : "false",
        weather_periodic ? "true" : "false", weather_period_sec, weather_duration_sec,
        timer_active ? "true" : "false", timer_ringing ? "true" : "false", timer_kind,
        timer_rem_sec, timer_total_sec);
    send_http_json(cfd, 200, "OK", resp);
}

static int route_match(const char *buf, const char *prefix) {
    size_t n = strlen(prefix);
    return strncmp(buf, prefix, n) == 0 && (buf[n] == ' ' || buf[n] == '?');
}

static void read_http_request(int cfd, char *buf, size_t buf_sz) {
    ssize_t total = 0;
    while (total < (ssize_t)buf_sz - 1) {
        ssize_t n = read(cfd, buf + total, buf_sz - 1 - (size_t)total);
        if (n <= 0) break;
        total += n;
        buf[total] = '\0';
        char *hdr_end = strstr(buf, "\r\n\r\n");
        if (hdr_end) {
            long clen = 0;
            *hdr_end = '\0'; /* search headers only */
            const char *cl = strcasestr(buf, "Content-Length:");
            if (cl) {
                long v = strtol(cl + 15, NULL, 10);
                if (v > 0) clen = (v > (long)(buf_sz - 1)) ? (long)(buf_sz - 1) : v;
            }
            *hdr_end = '\r';
            if ((long)(total - (hdr_end + 4 - buf)) >= clen) break;
        }
    }
    buf[total] = '\0';
}

static void dispatch_http_request(int cfd, const char *buf) {
    const char *hdr_end = strstr(buf, "\r\n\r\n");
    const char *body = hdr_end ? (hdr_end + 4) : "";
    if (route_match(buf, "GET /status")) handle_http_status(cfd);
    else if (route_match(buf, "POST /control")) handle_http_control(cfd, body);
    else if (route_match(buf, "GET /roomcal")) handle_http_roomcal_get(cfd);
    else if (route_match(buf, "POST /roomcal")) handle_http_roomcal_post(cfd, body);
    else if (route_match(buf, "GET /wireguard")) handle_http_wireguard(cfd);
    else send_http_json(cfd, 404, "Not Found", "{\"ok\":false,\"error\":\"not found\"}");
}

void *http_api_thread(void *arg) {
    (void)arg;
    int sfd = socket(AF_INET, SOCK_STREAM, 0);
    if (sfd < 0) {
        log_msg("http api socket failed: %s", strerror(errno));
        return NULL;
    }
    int opt = 1;
    setsockopt(sfd, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));

    struct sockaddr_in addr;
    memset(&addr, 0, sizeof(addr));
    addr.sin_family = AF_INET;
    addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    addr.sin_port = htons(LEDD_API_PORT);

    if (bind(sfd, (struct sockaddr *)&addr, sizeof(addr)) < 0 || listen(sfd, 8) < 0) {
        log_msg("http api bind/listen 127.0.0.1:%d failed: %s", LEDD_API_PORT, strerror(errno));
        close(sfd);
        return NULL;
    }
    log_msg("http api listening on 127.0.0.1:%d", LEDD_API_PORT);

    while (g_running) {
        struct pollfd pfd = { .fd = sfd, .events = POLLIN };
        if (poll(&pfd, 1, 250) <= 0) continue;
        int cfd = accept(sfd, NULL, NULL);
        if (cfd < 0) continue;

        struct timeval tv_rcv = { .tv_sec = 2, .tv_usec = 0 };
        struct timeval tv_snd = { .tv_sec = HTTP_SND_TIMEOUT_S, .tv_usec = 0 };
        setsockopt(cfd, SOL_SOCKET, SO_RCVTIMEO, &tv_rcv, sizeof(tv_rcv));
        setsockopt(cfd, SOL_SOCKET, SO_SNDTIMEO, &tv_snd, sizeof(tv_snd));

        char buf[HTTP_BUF_SIZE];
        read_http_request(cfd, buf, sizeof(buf));
        dispatch_http_request(cfd, buf);
        close(cfd);
    }
    close(sfd);
    return NULL;
}
