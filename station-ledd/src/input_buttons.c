#include <errno.h>
#include <fcntl.h>
#include <linux/input.h>
#include <poll.h>
#include <sys/ioctl.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

static int open_top_buttons(void) {
    int fd = open(BTN_DEV, O_RDONLY | O_NONBLOCK);
    if (fd < 0) return -1;
    ioctl(fd, EVIOCGRAB, 1);
    unsigned long sw_bits[2] = { 0, 0 };
    int muted = 0;
    if (ioctl(fd, EVIOCGSW(sizeof(sw_bits)), sw_bits) >= 0) {
        muted = (sw_bits[0] & (1UL << 14)) ? 1 : 0; /* SW_MUTE_DEVICE = 14 */
    }
    pthread_mutex_lock(&g_state.mtx);
    g_state.mic_muted = muted;
    if (muted) g_state.mic_mute_req = 1;
    pthread_mutex_unlock(&g_state.mtx);
    log_msg("gpio_keypad grabbed on %s (mic_muted=%d)", BTN_DEV, muted);
    return fd;
}

void *buttons_thread(void *arg) {
    (void)arg;
    int fd = -1;
    uint64_t last_alice_ms = 0;
    while (g_running) {
        if (fd < 0) {
            fd = open_top_buttons();
            if (fd < 0) { usleep(500000); continue; }
        }
        struct pollfd pfd = { .fd = fd, .events = POLLIN };
        int pr = poll(&pfd, 1, 150);
        if (pr <= 0) {
            if (pr < 0 && errno != EINTR) { close(fd); fd = -1; }
            continue;
        }
        if (pfd.revents & (POLLERR | POLLHUP | POLLNVAL)) {
            close(fd);
            fd = -1;
            continue;
        }
        struct input_event ev[16];
        ssize_t n = read(fd, ev, sizeof(ev));
        if (n < 0) {
            if (errno != EAGAIN && errno != EINTR) { close(fd); fd = -1; }
            continue;
        }
        int cnt = (int)(n / (ssize_t)sizeof(struct input_event));
        for (int i = 0; i < cnt; i++) {
            uint64_t t = now_ms();
            if (ev[i].type == EV_KEY && ev[i].code == 582 && ev[i].value == 1) {
                if (t - last_alice_ms >= 400ULL) {
                    last_alice_ms = t;
                    pthread_mutex_lock(&g_state.mtx);
                    g_state.charlotte_btn_req = 1;
                    pthread_mutex_unlock(&g_state.mtx);
                    log_msg("top Alice button pressed");
                }
            } else if (ev[i].type == EV_SW && ev[i].code == 14) {
                pthread_mutex_lock(&g_state.mtx);
                g_state.mic_muted = ev[i].value ? 1 : 0;
                g_state.mic_mute_req = 1;
                g_state.mic_overlay_until_ms = t + 1800ULL;
                pthread_mutex_unlock(&g_state.mtx);
            }
        }
    }
    if (fd >= 0) {
        ioctl(fd, EVIOCGRAB, 0);
        close(fd);
    }
    return NULL;
}

void *btn_action_thread(void *arg) {
    (void)arg;
    int poll_ticks = 0;
    int offline_polls = 0;
    uint64_t last_restart_ms = now_ms();
    while (g_running) {
        int do_mute = 0, muted_val = 0, do_alice = 0;
        pthread_mutex_lock(&g_state.mtx);
        if (g_state.mic_mute_req) {
            g_state.mic_mute_req = 0;
            do_mute = 1;
            muted_val = g_state.mic_muted;
        }
        if (g_state.charlotte_btn_req) {
            g_state.charlotte_btn_req = 0;
            do_alice = 1;
        }
        pthread_mutex_unlock(&g_state.mtx);

        if (do_mute) apply_mic_mute(muted_val);
        if (do_alice) trigger_charlotte_button();

        if (++poll_ticks >= 10) {
            poll_ticks = 0;
            char resp[2048];
            CharlotteState st = CH_OFFLINE;
            if (http_charlotte("GET", "/api/status", resp, sizeof(resp)) == 0) {
                st = parse_charlotte_state(resp);
                offline_polls = 0;
            } else {
                offline_polls++;
                uint64_t t = now_ms();
                if (offline_polls >= 24 && (t - last_restart_ms) >= 30000ULL) {
                    offline_polls = 0;
                    last_restart_ms = t;
                    log_msg("watchdog: Charlotte unreachable for 12s -> auto-restarting service");
                    autostart_charlotte_service();
                }
            }
            pthread_mutex_lock(&g_state.mtx);
            g_state.charlotte_state = st;
            pthread_mutex_unlock(&g_state.mtx);
        }
        usleep(50000);
    }
    return NULL;
}
