/* PDM/TDM/loopback input sharing interposer for Station Max audio HAL (ARM32 bionic).
 *
 * The stock HAL opens three capture PCMs for every input stream:
 *   card0/dev0 (TDM-B sy6045s, 2ch), card1/dev0 (Loopback, 2ch), card0/dev1 (PDM, 16ch)
 * and links them with pcm_link().  All three are exclusive.
 *
 * This shim opens the real devices once, links them once, and runs one pump
 * thread that reads the three linked streams in the same order as the stock
 * HAL.  Every AudioRecord stream gets fan-out copies from ring buffers.
 */
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdarg.h>
#include <fcntl.h>
#include <unistd.h>
#include <pthread.h>
#include <dlfcn.h>

struct pcm;
struct timespec;
extern int clock_gettime(int, struct timespec *);
struct ts32 { int tv_sec; int tv_nsec; };
static unsigned long now_ms(void){ struct ts32 t; if (clock_gettime(1,(struct timespec*)&t)!=0) return 0; return (unsigned long)t.tv_sec*1000u + (unsigned long)(t.tv_nsec/1000000); }

#define LOG_PATH "/data/local/tmp/pdm_shim.log"
#define CAPTURE_FLAG 0x10000000u
#define FAKE_MAGIC 0x50444D46u
#define RING_FRAMES 32768u
#define MAX_SOURCES 8

static void log_raw(const char *s, int len) {
    int fd = open(LOG_PATH, O_WRONLY | O_CREAT | O_APPEND, 0666);
    if (fd >= 0) { write(fd, s, len); close(fd); }
}
static char *put_str(char *p, const char *s) { while (*s) *p++ = *s++; return p; }
static char *put_u(char *p, unsigned long v) {
    char tmp[24]; int n = 0;
    if (!v) { *p++ = '0'; return p; }
    while (v) { tmp[n++] = (char)('0' + (v % 10)); v /= 10; }
    while (n) *p++ = tmp[--n];
    return p;
}
static char *put_x(char *p, unsigned long v) {
    const char *h = "0123456789abcdef";
    char tmp[20]; int n = 0;
    if (!v) { *p++ = '0'; return p; }
    while (v) { tmp[n++] = h[v & 15]; v >>= 4; }
    while (n) *p++ = tmp[--n];
    return p;
}
static void log_line(const char *tag, unsigned long v1, unsigned long v2, unsigned long v3) {
    char buf[200]; char *p = buf;
    p = put_str(p, tag);
    p = put_str(p, " "); p = put_u(p, v1);
    p = put_str(p, " "); p = put_u(p, v2);
    p = put_str(p, " "); p = put_u(p, v3);
    *p++ = '\n'; log_raw(buf, (int)(p - buf));
}

typedef struct pcm *(*open_fn)(unsigned int, unsigned int, unsigned int, void *);
typedef int (*close_fn)(struct pcm *);
typedef int (*read_fn)(struct pcm *, void *, unsigned int);
typedef int (*write_fn)(struct pcm *, const void *, unsigned int);
typedef int (*is_ready_fn)(const struct pcm *);
typedef int (*stop_fn)(struct pcm *);
typedef const char *(*get_error_fn)(const struct pcm *);
typedef unsigned int (*frames_to_bytes_fn)(const struct pcm *, unsigned int);
typedef int (*link_fn)(struct pcm *, struct pcm *);
typedef int (*unlink_fn)(struct pcm *);
typedef int (*ioctl_fn)(struct pcm *, int, unsigned long);
typedef int (*htimestamp_fn)(struct pcm *, unsigned int *, struct timespec *);

static open_fn real_open;
static close_fn real_close;
static read_fn real_read;
static write_fn real_write;
static is_ready_fn real_is_ready;
static stop_fn real_stop;
static get_error_fn real_get_error;
static frames_to_bytes_fn real_frames_to_bytes;
static link_fn real_link;
static unlink_fn real_unlink;
static ioctl_fn real_ioctl;
static htimestamp_fn real_htimestamp;
static void *real_handle;
static volatile int resolve_guard = 0;
static volatile int resolved = 0;

static void *real_sym(const char *name) {
    if (!real_handle) {
        real_handle = dlopen("libtinyalsav2.so", RTLD_LAZY);
        if (!real_handle) real_handle = dlopen("/system/lib/libtinyalsav2.so", RTLD_LAZY);
    }
    void *p = 0;
    if (real_handle) p = dlsym(real_handle, name);
    if (!p) p = dlsym(RTLD_NEXT, name);
    return p;
}
static void resolve(void) {
    if (__atomic_load_n(&resolved, __ATOMIC_ACQUIRE)) return;
    while (__atomic_test_and_set(&resolve_guard, __ATOMIC_ACQUIRE)) { usleep(50); }
    if (!__atomic_load_n(&resolved, __ATOMIC_RELAXED)) {
        real_open = (open_fn)real_sym("pcm_open");
        real_close = (close_fn)real_sym("pcm_close");
        real_read = (read_fn)real_sym("pcm_read");
        real_write = (write_fn)real_sym("pcm_write");
        real_is_ready = (is_ready_fn)real_sym("pcm_is_ready");
        real_stop = (stop_fn)real_sym("pcm_stop");
        real_get_error = (get_error_fn)real_sym("pcm_get_error");
        real_frames_to_bytes = (frames_to_bytes_fn)real_sym("pcm_frames_to_bytes");
        real_link = (link_fn)real_sym("pcm_link");
        real_unlink = (unlink_fn)real_sym("pcm_unlink");
        real_ioctl = (ioctl_fn)real_sym("pcm_ioctl");
        real_htimestamp = (htimestamp_fn)real_sym("pcm_get_htimestamp");
        __atomic_store_n(&resolved, 1, __ATOMIC_RELEASE);
    }
    __atomic_clear(&resolve_guard, __ATOMIC_RELEASE);
}

typedef struct Source {
    int used;
    unsigned int card, dev, channels, rate, period_size, frame_size;
    unsigned char *ring;
    volatile unsigned int write_frames;
    struct pcm *real;
    int refs;
} Source;

typedef struct FakePcm {
    uint32_t magic;
    Source *src;
    unsigned int read_frames;
    int stopped;
} FakePcm;

static Source g_sources[MAX_SOURCES];
static Source *g_pdm = 0;
static Source *g_tdm = 0;
static Source *g_loop = 0;
static volatile int g_lock = 0;
static volatile int g_pump_run = 0;
static int g_pump_started = 0;
static pthread_t g_pump_thread;
static int g_link_tdm = 0;
static int g_link_loop = 0;
static unsigned long g_burst_ts = 0;
static unsigned int g_burst_base = 0;

static void lock_g(void) { while (__atomic_test_and_set(&g_lock, __ATOMIC_ACQUIRE)) { usleep(50); } }
static void unlock_g(void) { __atomic_clear(&g_lock, __ATOMIC_RELEASE); }

static int is_fake_pcm(const struct pcm *p) {
    if (!p) return 0;
    const volatile uint32_t *m = (const volatile uint32_t *)p;
    return *m == FAKE_MAGIC;
}

static void copy_to_ring(Source *s, const unsigned char *src, unsigned int start_frame, unsigned int frames) {
    unsigned int pos = start_frame % RING_FRAMES;
    unsigned int done = 0;
    while (done < frames) {
        unsigned int chunk = frames - done;
        unsigned int avail = RING_FRAMES - pos;
        if (chunk > avail) chunk = avail;
        unsigned char *dst = s->ring + (size_t)pos * s->frame_size;
        const unsigned char *sp = src + (size_t)done * s->frame_size;
        for (unsigned int i = 0; i < chunk * s->frame_size; i++) dst[i] = sp[i];
        done += chunk;
        pos = 0;
    }
}

static void *pump_thread(void *arg) {
    (void)arg;
    Source *tdm = g_tdm, *loop = g_loop, *pdm = g_pdm;
    if (!tdm || !loop || !pdm) { g_pump_run = 0; return 0; }
    unsigned int n_tdm = tdm->period_size * tdm->frame_size;
    unsigned int n_loop = loop->period_size * loop->frame_size;
    unsigned int n_pdm = pdm->period_size * pdm->frame_size;
    unsigned char *b_tdm = (unsigned char *)malloc(n_tdm);
    unsigned char *b_loop = (unsigned char *)malloc(n_loop);
    unsigned char *b_pdm = (unsigned char *)malloc(n_pdm);
    if (!b_tdm || !b_loop || !b_pdm) {
        free(b_tdm); free(b_loop); free(b_pdm);
        g_pump_run = 0;
        return 0;
    }
    int logged_err = 0;
    while (__atomic_load_n(&g_pump_run, __ATOMIC_ACQUIRE)) {
        int r1 = real_read ? real_read(tdm->real, b_tdm, n_tdm) : -1;
        int r2 = real_read ? real_read(loop->real, b_loop, n_loop) : -1;
        int r3 = real_read ? real_read(pdm->real, b_pdm, n_pdm) : -1;
        if (r1 != 0 || r2 != 0 || r3 != 0) {
            if (!logged_err) {
                logged_err = 1;
                log_line("PUMP_ERR", (unsigned long)(long)r1, (unsigned long)(long)r2, (unsigned long)(long)r3);
            }
            usleep(2000);
            continue;
        }
        logged_err = 0;
        unsigned int frames = tdm->period_size;
        if (loop->period_size < frames) frames = loop->period_size;
        if (pdm->period_size < frames) frames = pdm->period_size;
        unsigned int w = __atomic_load_n(&pdm->write_frames, __ATOMIC_RELAXED);
        copy_to_ring(tdm, b_tdm, w, frames);
        copy_to_ring(loop, b_loop, w, frames);
        copy_to_ring(pdm, b_pdm, w, frames);
        __atomic_store_n(&tdm->write_frames, w + frames, __ATOMIC_RELEASE);
        __atomic_store_n(&loop->write_frames, w + frames, __ATOMIC_RELEASE);
        __atomic_store_n(&pdm->write_frames, w + frames, __ATOMIC_RELEASE);
    }
    free(b_tdm); free(b_loop); free(b_pdm);
    return 0;
}

static Source *find_or_create_locked(unsigned int card, unsigned int dev, unsigned int flags, void *config, unsigned int *err) {
    for (int i = 0; i < MAX_SOURCES; i++) {
        if (g_sources[i].used && g_sources[i].card == card && g_sources[i].dev == dev) return &g_sources[i];
    }
    Source *s = 0;
    for (int i = 0; i < MAX_SOURCES; i++) if (!g_sources[i].used) { s = &g_sources[i]; break; }
    if (!s) { *err = 1; return 0; }
    unsigned int *c = (unsigned int *)config;
    unsigned int channels = c ? c[0] : 0;
    unsigned int rate = c ? c[1] : 0;
    unsigned int period = c ? c[2] : 0;
    if (channels == 0 || channels > 16) channels = 2;
    if (period == 0) period = 1024;
    unsigned int frame_size = channels * 2;
    struct pcm *real = real_open ? real_open(card, dev, flags, config) : 0;
    if (!real) { *err = 2; return 0; }
    unsigned char *ring = (unsigned char *)malloc((size_t)RING_FRAMES * frame_size);
    if (!ring) { if (real_close) real_close(real); *err = 3; return 0; }
    for (size_t i = 0; i < (size_t)RING_FRAMES * frame_size; i++) ring[i] = 0;
    s->used = 1;
    s->card = card; s->dev = dev;
    s->channels = channels; s->rate = rate; s->period_size = period; s->frame_size = frame_size;
    s->ring = ring; s->write_frames = 0; s->real = real; s->refs = 0;
    return s;
}

static int total_refs_locked(void) {
    int t = 0;
    for (int i = 0; i < MAX_SOURCES; i++) if (g_sources[i].used) t += g_sources[i].refs;
    return t;
}

/* Called with g_lock held. */
static void ensure_pump_locked(void) {
    if (g_pump_started) return;
    if (!g_pdm || !g_tdm || !g_loop) return;
    g_pump_run = 1;
    if (pthread_create(&g_pump_thread, 0, pump_thread, 0) == 0) {
        g_pump_started = 1;
    } else {
        g_pump_run = 0;
    }
}

static void teardown_locked(void) {
    g_pump_run = 0;
    if (g_pump_started) {
        pthread_t th = g_pump_thread;
        g_pump_started = 0;
        pthread_join(th, 0);
    }
    for (int i = 0; i < MAX_SOURCES; i++) {
        Source *s = &g_sources[i];
        if (!s->used) continue;
        if (s->real) {
            if (real_stop) real_stop(s->real);
            if (real_close) real_close(s->real);
        }
        free(s->ring);
        s->ring = 0; s->real = 0; s->used = 0; s->refs = 0;
    }
    g_pdm = g_tdm = g_loop = 0;
    g_link_tdm = g_link_loop = 0;
}

static struct pcm *make_fake(Source *s, unsigned int base) {
    FakePcm *f = (FakePcm *)malloc(sizeof(FakePcm));
    if (!f) return 0;
    f->magic = FAKE_MAGIC;
    f->src = s;
    f->read_frames = base;
    f->stopped = 0;
    return (struct pcm *)f;
}

__attribute__((visibility("default")))
struct pcm *pcm_open(unsigned int card, unsigned int device, unsigned int flags, void *config) {
    resolve();
    int is_shared = (flags & CAPTURE_FLAG) &&
        ((card == 0 && (device == 0 || device == 1)) || (card == 1 && device == 0));
    if (!is_shared) {
        return real_open ? real_open(card, device, flags, config) : 0;
    }
    lock_g();
    unsigned int err = 0;
    Source *s = find_or_create_locked(card, device, flags, config, &err);
    if (!s) {
        unlock_g();
        log_line("OPEN_FAIL", card * 10 + device, err, 0);
        return 0;
    }
    unsigned long tnow = now_ms();
    if (g_burst_ts == 0 || (tnow - g_burst_ts) > 50 || tnow < g_burst_ts) {
        g_burst_ts = tnow;
        g_burst_base = g_pdm ? __atomic_load_n(&g_pdm->write_frames, __ATOMIC_ACQUIRE) : 0;
    }
    struct pcm *f = make_fake(s, g_burst_base);
    if (!f) { unlock_g(); return 0; }
    s->refs++;
    if (card == 0 && device == 1) g_pdm = s;
    else if (card == 0 && device == 0) g_tdm = s;
    else if (card == 1 && device == 0) g_loop = s;
    unlock_g();
    return f;
}

__attribute__((visibility("default")))
int pcm_close(struct pcm *pcm) {
    resolve();
    if (!is_fake_pcm(pcm)) return real_close ? real_close(pcm) : -1;
    FakePcm *f = (FakePcm *)pcm;
    Source *s = f->src;
    f->magic = 0;
    free(f);
    lock_g();
    if (s->refs > 0) s->refs--;
    if (total_refs_locked() == 0) teardown_locked();
    unlock_g();
    return 0;
}

__attribute__((visibility("default")))
int pcm_read(struct pcm *pcm, void *data, unsigned int count) {
    resolve();
    if (!is_fake_pcm(pcm)) return real_read ? real_read(pcm, data, count) : -1;
    FakePcm *f = (FakePcm *)pcm;
    Source *s = f->src;
    unsigned int frames = count / s->frame_size;
    if (frames == 0) return 0;
    lock_g();
    ensure_pump_locked();
    unlock_g();
    unsigned int start = f->read_frames;
    for (;;) {
        if (!__atomic_load_n(&g_pump_run, __ATOMIC_ACQUIRE)) return -32;
        unsigned int w = __atomic_load_n(&s->write_frames, __ATOMIC_ACQUIRE);
        unsigned int behind = w - start;
        if (behind > RING_FRAMES) { start = w - RING_FRAMES; behind = RING_FRAMES; }
        if (behind >= frames) break;
        usleep(1000);
    }
    unsigned int pos = start % RING_FRAMES;
    unsigned int done = 0;
    unsigned char *dst = (unsigned char *)data;
    while (done < frames) {
        unsigned int chunk = frames - done;
        unsigned int avail = RING_FRAMES - pos;
        if (chunk > avail) chunk = avail;
        const unsigned char *sp = s->ring + (size_t)pos * s->frame_size;
        unsigned char *d = dst + (size_t)done * s->frame_size;
        for (unsigned int i = 0; i < chunk * s->frame_size; i++) d[i] = sp[i];
        done += chunk;
        pos = 0;
    }
    f->read_frames = start + frames;
    return 0;
}

__attribute__((visibility("default")))
int pcm_write(struct pcm *pcm, const void *data, unsigned int count) {
    resolve();
    if (is_fake_pcm(pcm)) return -1;
    return real_write ? real_write(pcm, data, count) : -1;
}
__attribute__((visibility("default")))
int pcm_is_ready(const struct pcm *pcm) {
    resolve();
    if (is_fake_pcm(pcm)) return 1;
    return real_is_ready ? real_is_ready(pcm) : 0;
}
__attribute__((visibility("default")))
int pcm_stop(struct pcm *pcm) {
    resolve();
    if (is_fake_pcm(pcm)) { ((FakePcm *)pcm)->stopped = 1; return 0; }
    return real_stop ? real_stop(pcm) : -1;
}
__attribute__((visibility("default")))
const char *pcm_get_error(const struct pcm *pcm) {
    resolve();
    if (is_fake_pcm(pcm)) return "";
    return real_get_error ? real_get_error(pcm) : "pdm_shim_no_real";
}
__attribute__((visibility("default")))
unsigned int pcm_frames_to_bytes(const struct pcm *pcm, unsigned int frames) {
    resolve();
    if (is_fake_pcm(pcm)) return frames * ((FakePcm *)pcm)->src->frame_size;
    return real_frames_to_bytes ? real_frames_to_bytes(pcm, frames) : 0;
}

__attribute__((visibility("default")))
int pcm_link(struct pcm *pcm1, struct pcm *pcm2) {
    resolve();
    if (!is_fake_pcm(pcm1) || !is_fake_pcm(pcm2)) {
        if (is_fake_pcm(pcm1) || is_fake_pcm(pcm2)) return 0;
        return real_link ? real_link(pcm1, pcm2) : -1;
    }
    Source *s1 = ((FakePcm *)pcm1)->src;
    Source *s2 = ((FakePcm *)pcm2)->src;
    if (!s1 || !s2 || s1 == s2) return 0;
    lock_g();
    int rc = 0;
    if ((s1 == g_pdm && s2 == g_tdm) || (s2 == g_pdm && s1 == g_tdm)) {
        if (!g_link_tdm) {
            if (real_link) rc = real_link(g_pdm->real, g_tdm->real);
            if (rc == 0) g_link_tdm = 1;
            else log_line("LINK_ERR_TDM", (unsigned long)(long)rc, 0, 0);
        }
    } else if ((s1 == g_pdm && s2 == g_loop) || (s2 == g_pdm && s1 == g_loop)) {
        if (!g_link_loop) {
            if (real_link) rc = real_link(g_pdm->real, g_loop->real);
            if (rc == 0) g_link_loop = 1;
            else log_line("LINK_ERR_LOOP", (unsigned long)(long)rc, 0, 0);
        }
    } else if (real_link) {
        rc = real_link(s1->real, s2->real);
    }
    unlock_g();
    return rc;
}
__attribute__((visibility("default")))
int pcm_unlink(struct pcm *pcm) {
    resolve();
    if (is_fake_pcm(pcm)) return 0;
    return real_unlink ? real_unlink(pcm) : -1;
}
__attribute__((visibility("default")))
int pcm_ioctl(struct pcm *pcm, int request, ...) {
    resolve();
    va_list ap; va_start(ap, request); unsigned long arg = va_arg(ap, unsigned long); va_end(ap);
    if (is_fake_pcm(pcm)) return 0;
    return real_ioctl ? real_ioctl(pcm, request, arg) : -1;
}
__attribute__((visibility("default")))
int pcm_get_htimestamp(struct pcm *pcm, unsigned int *avail, struct timespec *tstamp) {
    resolve();
    if (is_fake_pcm(pcm)) {
        if (avail) *avail = 0;
        if (tstamp) { int *t = (int *)tstamp; t[0] = 0; t[1] = 0; }
        return 0;
    }
    return real_htimestamp ? real_htimestamp(pcm, avail, tstamp) : -1;
}
