#include <errno.h>
#include <fcntl.h>
#include <linux/input.h>
#include <poll.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

void *wheel_thread(void *arg) {
    (void)arg;
    int fd = -1;
    while (g_running) {
        if (fd < 0) {
            fd = open(WHEEL_DEV, O_RDONLY | O_NONBLOCK);
            if (fd >= 0) {
                if (ioctl(fd, EVIOCGRAB, 1) == 0) {
                    log_msg("rotary-volume grabbed on %s", WHEEL_DEV);
                } else {
                    log_msg("rotary-volume opened on %s (grab err: %s)", WHEEL_DEV, strerror(errno));
                }
            } else {
                usleep(500000);
                continue;
            }
        }

        struct pollfd pfd = { .fd = fd, .events = POLLIN };
        int pr = poll(&pfd, 1, 100);
        if (pr <= 0) {
            if (pr < 0 && errno != EINTR) {
                close(fd);
                fd = -1;
            }
            continue;
        }

        struct input_event ev[16];
        ssize_t n = read(fd, ev, sizeof(ev));
        if (n < 0) {
            if (errno != EAGAIN && errno != EINTR) {
                close(fd);
                fd = -1;
            }
            continue;
        }

        int cnt = (int)(n / (ssize_t)sizeof(struct input_event));
        for (int i = 0; i < cnt; i++) {
            if (ev[i].type == EV_KEY && ev[i].value == 1) {
                int delta = 0;
                if (ev[i].code == 104) delta = 1;       /* KEY_PAGEUP = Vol+ */
                else if (ev[i].code == 109) delta = -1; /* KEY_PAGEDOWN = Vol- */
                if (delta != 0) {
                    uint64_t t = now_ms();
                    pthread_mutex_lock(&g_state.mtx);
                    state_record_vol_event(g_state.vol_level + delta, delta, delta, t, 2300ULL, 0ULL);
                    pthread_mutex_unlock(&g_state.mtx);
                }
            }
        }
    }
    if (fd >= 0) {
        ioctl(fd, EVIOCGRAB, 0);
        close(fd);
    }
    return NULL;
}
