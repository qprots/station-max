#define _GNU_SOURCE
#include <fcntl.h>
#include <linux/input.h>
#include <linux/uinput.h>
#include <pthread.h>
#include <stdarg.h>
#include <stdio.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_util.h"

volatile sig_atomic_t g_running = 1;
static FILE *g_log = NULL;
static pthread_mutex_t g_log_mtx = PTHREAD_MUTEX_INITIALIZER;

void log_open(int append) {
    pthread_mutex_lock(&g_log_mtx);
    g_log = fopen(LOG_PATH, append ? "a" : "w");
    pthread_mutex_unlock(&g_log_mtx);
}

void log_close(void) {
    pthread_mutex_lock(&g_log_mtx);
    if (g_log) {
        fclose(g_log);
        g_log = NULL;
    }
    pthread_mutex_unlock(&g_log_mtx);
}

void log_msg(const char *fmt, ...) {
    pthread_mutex_lock(&g_log_mtx);
    if (!g_log) { pthread_mutex_unlock(&g_log_mtx); return; }
    time_t now = time(NULL);
    struct tm tm_now;
    localtime_r(&now, &tm_now);
    fprintf(g_log, "[%02d:%02d:%02d] ", tm_now.tm_hour, tm_now.tm_min, tm_now.tm_sec);
    va_list ap;
    va_start(ap, fmt);
    vfprintf(g_log, fmt, ap);
    va_end(ap);
    fputc('\n', g_log);
    fflush(g_log);
    pthread_mutex_unlock(&g_log_mtx);
}

void on_sig(int sig) {
    (void)sig;
    g_running = 0;
}

uint64_t now_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000ULL + (uint64_t)ts.tv_nsec / 1000000ULL;
}

float clampf(float v, float lo, float hi) {
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

void get_local_hhmmss(int utc_offset_sec, int *hh, int *mm, int *ss) {
    time_t t = time(NULL) + (time_t)utc_offset_sec;
    struct tm tm_loc;
    gmtime_r(&t, &tm_loc);
    *hh = tm_loc.tm_hour;
    *mm = tm_loc.tm_min;
    if (ss) *ss = tm_loc.tm_sec;
}

int run_argv_as_shell(const char *const argv[], char *out, size_t out_sz, int set_shell_ctx) {
    int pfd[2];
    if (pipe(pfd) < 0) return -1;
    pid_t pid = fork();
    if (pid < 0) {
        close(pfd[0]);
        close(pfd[1]);
        return -1;
    }
    if (pid == 0) {
        close(pfd[0]);
        dup2(pfd[1], STDOUT_FILENO);
        int devnull = open("/dev/null", O_WRONLY);
        if (devnull >= 0) {
            dup2(devnull, STDERR_FILENO);
            close(devnull);
        }
        close(pfd[1]);
        if (set_shell_ctx) {
            int sfd = open("/proc/self/attr/exec", O_WRONLY);
            if (sfd >= 0) {
                (void)write(sfd, "u:r:shell:s0", 12);
                close(sfd);
            }
        }
        execv(argv[0], (char *const *)argv);
        _exit(127);
    }
    close(pfd[1]);
    size_t off = 0;
    while (off + 1 < out_sz) {
        ssize_t r = read(pfd[0], out + off, out_sz - 1 - off);
        if (r <= 0) break;
        off += (size_t)r;
    }
    close(pfd[0]);
    out[off] = '\0';
    int status = 0;
    waitpid(pid, &status, 0);
    return (WIFEXITED(status) && WEXITSTATUS(status) == 0) ? 0 : -1;
}

int run_cmd_as_shell(const char *cmd, const char *arg1, const char *arg2,
                     char *out, size_t out_sz, int set_shell_ctx) {
    const char *argv[4] = { cmd, arg1, arg2, NULL };
    return run_argv_as_shell(argv, out, out_sz, set_shell_ctx);
}

int write_cfg_int(const char *path, int val) {
    FILE *f = fopen(path, "w");
    if (!f) return -1;
    fprintf(f, "%d\n", val);
    fclose(f);
    return 0;
}

int read_manual_cfg(const char *path, int min_v, int max_v, int *out_v) {
    FILE *f = fopen(path, "r");
    if (!f) return 0;
    int v = 0;
    int ok = (fscanf(f, "%d", &v) == 1 && v >= min_v && v <= max_v);
    fclose(f);
    if (ok) *out_v = v;
    return ok;
}

static void emit_ev(int fd, uint16_t type, uint16_t code, int32_t value) {
    struct input_event ev;
    memset(&ev, 0, sizeof(ev));
    ev.type = type;
    ev.code = code;
    ev.value = value;
    (void)write(fd, &ev, sizeof(ev));
}

int inject_key_uinput(int linux_key) {
    int fd = open("/dev/uinput", O_WRONLY | O_NONBLOCK);
    if (fd < 0) return -1;
    if (ioctl(fd, UI_SET_EVBIT, EV_KEY) < 0 || ioctl(fd, UI_SET_KEYBIT, linux_key) < 0) {
        close(fd);
        return -1;
    }
    struct uinput_user_dev uidev;
    memset(&uidev, 0, sizeof(uidev));
    snprintf(uidev.name, UINPUT_MAX_NAME_SIZE, "station-ledd-keys");
    uidev.id.bustype = BUS_VIRTUAL;
    uidev.id.vendor = 0x18d1;
    uidev.id.product = 0x0053;
    uidev.id.version = 1;
    if (write(fd, &uidev, sizeof(uidev)) < 0 || ioctl(fd, UI_DEV_CREATE) < 0) {
        close(fd);
        return -1;
    }
    usleep(150000);
    emit_ev(fd, EV_KEY, (uint16_t)linux_key, 1);
    emit_ev(fd, EV_SYN, SYN_REPORT, 0);
    usleep(40000);
    emit_ev(fd, EV_KEY, (uint16_t)linux_key, 0);
    emit_ev(fd, EV_SYN, SYN_REPORT, 0);
    usleep(60000);
    ioctl(fd, UI_DEV_DESTROY);
    close(fd);
    return 0;
}
