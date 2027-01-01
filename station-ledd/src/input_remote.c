#include <errno.h>
#include <fcntl.h>
#include <linux/input.h>
#include <poll.h>
#include <stdio.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

static int open_yandex_remote(char *found_path, size_t sz) {
    char path[32], name[128];
    for (int i = 0; i < 16; i++) {
        snprintf(path, sizeof(path), "/dev/input/event%d", i);
        int fd = open(path, O_RDONLY | O_NONBLOCK);
        if (fd < 0) continue;
        memset(name, 0, sizeof(name));
        if (ioctl(fd, EVIOCGNAME(sizeof(name) - 1), name) >= 0) {
            if (strstr(name, "Yandex Remote") != NULL) {
                snprintf(found_path, sz, "%s", path);
                return fd;
            }
        }
        close(fd);
    }
    return -1;
}

static void handle_remote_key(const struct input_event *ev, uint64_t *last_alice_ms) {
    int delta = 0;
    int is_mute = 0;
    int is_alice = 0;
    if (ev->code == 115) delta = 1;       /* KEY_VOLUMEUP */
    else if (ev->code == 114) delta = -1; /* KEY_VOLUMEDOWN */
    else if (ev->code == 113 && ev->value == 1) is_mute = 1;
    else if ((ev->code == 582 || ev->code == 217) && ev->value == 1) is_alice = 1;

    uint64_t t = now_ms();
    if (is_alice) {
        if (t - *last_alice_ms >= 400ULL) {
            *last_alice_ms = t;
            pthread_mutex_lock(&g_state.mtx);
            g_state.charlotte_btn_req = 1;
            pthread_mutex_unlock(&g_state.mtx);
            log_msg("remote Alice button pressed (code=%u)", ev->code);
        }
    } else if (delta != 0 || is_mute) {
        pthread_mutex_lock(&g_state.mtx);
        int nl = g_state.vol_level;
        if (is_mute) {
            if (nl > 0) {
                g_state.vol_pre_mute = nl;
                nl = 0;
            } else {
                nl = (g_state.vol_pre_mute > 0) ? g_state.vol_pre_mute : 4;
            }
        } else {
            nl += delta;
        }
        state_record_vol_event(nl, is_mute ? -2 : delta, is_mute ? -1 : delta, t, 2300ULL, 45ULL);
        pthread_mutex_unlock(&g_state.mtx);
    }
}

void *remote_thread(void *arg) {
    (void)arg;
    int fd = -1;
    uint64_t last_alice_ms = 0;
    char dev_path[32] = "";
    while (g_running) {
        if (fd < 0) {
            fd = open_yandex_remote(dev_path, sizeof(dev_path));
            if (fd >= 0) {
                log_msg("remote-volume listening on %s", dev_path);
            } else {
                for (int i = 0; i < 10 && g_running; i++) usleep(100000);
                continue;
            }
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
            if (ev[i].type == EV_KEY && (ev[i].value == 1 || ev[i].value == 2)) {
                handle_remote_key(&ev[i], &last_alice_ms);
            }
        }
    }
    if (fd >= 0) close(fd);
    return NULL;
}
