#include <arpa/inet.h>
#include <netinet/in.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

int http_charlotte(const char *method, const char *path, char *resp, size_t resp_sz) {
    if (!resp || resp_sz == 0) return -1;
    int s = socket(AF_INET, SOCK_STREAM, 0);
    if (s < 0) return -1;

    struct timeval tv = { .tv_sec = 0, .tv_usec = 300000 };
    setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
    setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));

    struct sockaddr_in addr = { .sin_family = AF_INET, .sin_port = htons(CHARLOTTE_PORT), .sin_addr.s_addr = htonl(INADDR_LOOPBACK) };
    if (connect(s, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        close(s);
        return -1;
    }

    char req[256];
    int rlen = snprintf(req, sizeof(req),
                        "%s %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
                        method, path, CHARLOTTE_PORT);
    if (rlen <= 0 || (size_t)rlen >= sizeof(req)) {
        close(s);
        return -1;
    }
    size_t sent = 0;
    while (sent < (size_t)rlen) {
        ssize_t w = send(s, req + sent, (size_t)rlen - sent, 0);
        if (w <= 0) { close(s); return -1; }
        sent += (size_t)w;
    }

    size_t off = 0;
    while (off + 1 < resp_sz) {
        ssize_t n = recv(s, resp + off, resp_sz - 1 - off, 0);
        if (n <= 0) break;
        off += (size_t)n;
    }
    resp[off] = '\0';
    close(s);
    return (off > 0) ? 0 : -1;
}

CharlotteState parse_charlotte_state(const char *resp) {
    if (strstr(resp, "\"SPEAKING\"") != NULL) return CH_SPEAKING;
    if (strstr(resp, "\"LISTENING\"") != NULL) return CH_LISTENING;
    if (strstr(resp, "\"CONNECTING\"") != NULL) return CH_CONNECTING;
    if (strstr(resp, "\"WAKE_WAIT\"") != NULL) return CH_WAKE;
    if (strstr(resp, "\"IDLE\"") != NULL || strstr(resp, "\"ERROR\"") != NULL) return CH_IDLE;
    return CH_IDLE;
}

void apply_mic_mute(int muted) {
    const char *v = muted ? "1" : "0";
    char out[64];
    for (int id = 24; id <= 27; id++) {
        char id_str[8];
        snprintf(id_str, sizeof(id_str), "%d", id);
        const char *argv[] = { "/system/bin/tinymix2", "-D", "0", "set", id_str, v, NULL };
        run_argv_as_shell(argv, out, sizeof(out), 0);
    }
    char resp[1024];
    if (http_charlotte("GET", "/api/status", resp, sizeof(resp)) == 0) {
        http_charlotte("POST", muted ? "/api/stop" : "/api/wake", resp, sizeof(resp));
        pthread_mutex_lock(&g_state.mtx);
        g_state.charlotte_state = muted ? CH_IDLE : CH_WAKE;
        pthread_mutex_unlock(&g_state.mtx);
    }
    log_msg("mic-mute -> %s", muted ? "MUTED" : "UNMUTED");
}

static int ensure_charlotte_online(char *resp, size_t resp_sz) {
    if (http_charlotte("GET", "/api/status", resp, resp_sz) == 0) return 0;

    log_msg("Charlotte offline -> launching com.station.gemini/.MainActivity");
    const char *argv[] = { "/system/bin/am", "start", "-n", "com.station.gemini/.MainActivity", NULL };
    char out[256];
    run_argv_as_shell(argv, out, sizeof(out), 1);

    for (int i = 0; i < 18 && g_running; i++) {
        usleep(250000);
        if (http_charlotte("GET", "/api/status", resp, resp_sz) == 0) return 0;
    }
    log_msg("Charlotte launch timeout on port %d", CHARLOTTE_PORT);
    return -1;
}

void autostart_charlotte_service(void) {
    char resp[512];
    if (http_charlotte("GET", "/api/status", resp, sizeof(resp)) == 0) return;
    log_msg("Charlotte offline after boot -> broadcasting ACTION_AUTO_START");
    const char *argv[] = {
        "/system/bin/am", "broadcast",
        "-n", "com.station.gemini/.BootReceiver",
        "-a", "com.station.gemini.ACTION_AUTO_START",
        NULL
    };
    char out[256];
    run_argv_as_shell(argv, out, sizeof(out), 1);
}

void trigger_charlotte_button(void) {
    pthread_mutex_lock(&g_state.mtx);
    int ringing = g_state.timer_ringing;
    int muted = g_state.mic_muted;
    pthread_mutex_unlock(&g_state.mtx);

    if (ringing) {
        char dresp[512];
        http_charlotte("POST", "/api/alerts/dismiss", dresp, sizeof(dresp));
        pthread_mutex_lock(&g_state.mtx);
        g_state.timer_ringing = 0;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("alice-btn dismissed ringing alert");
        return;
    }

    if (muted) {
        uint64_t t = now_ms();
        pthread_mutex_lock(&g_state.mtx);
        g_state.mic_overlay_until_ms = t + 1800ULL;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("alice-btn ignored (mic muted)");
        return;
    }

    char resp[2048];
    if (ensure_charlotte_online(resp, sizeof(resp)) != 0) return;

    CharlotteState st = parse_charlotte_state(resp);
    if (st == CH_CONNECTING || st == CH_LISTENING || st == CH_SPEAKING) {
        http_charlotte("POST", "/api/stop", resp, sizeof(resp));
        http_charlotte("POST", "/api/wake", resp, sizeof(resp));
        pthread_mutex_lock(&g_state.mtx);
        g_state.charlotte_state = CH_WAKE;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("Charlotte -> stopped & returned to wake");
    } else {
        http_charlotte("POST", "/api/start", resp, sizeof(resp));
        pthread_mutex_lock(&g_state.mtx);
        g_state.charlotte_state = CH_CONNECTING;
        pthread_mutex_unlock(&g_state.mtx);
        log_msg("Charlotte -> started live session");
    }
}
