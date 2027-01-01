#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <poll.h>
#include <sound/asound.h>
#include <stdint.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>
#include "ledd_audio.h"
#include "ledd_config.h"
#include "ledd_state.h"
#include "ledd_util.h"

static void mask_set(struct snd_mask *m, unsigned int bit) {
    m->bits[bit / 32] |= (1U << (bit % 32));
}

static void interval_set_single(struct snd_interval *iv, unsigned int val) {
    iv->min = val;
    iv->max = val;
    iv->openmin = 0;
    iv->openmax = 0;
    iv->integer = 1;
    iv->empty = 0;
}

static int open_aloop_capture(void) {
    int fd = open(PCM_DEV, O_RDWR | O_NONBLOCK);
    if (fd < 0) return -1;

    struct snd_pcm_hw_params hw;
    memset(&hw, 0, sizeof(hw));
    for (int i = 0; i < SNDRV_PCM_HW_PARAM_LAST_MASK - SNDRV_PCM_HW_PARAM_FIRST_MASK + 1; i++) {
        memset(&hw.masks[i], 0xff, sizeof(struct snd_mask));
    }
    for (int i = 0; i < SNDRV_PCM_HW_PARAM_LAST_INTERVAL - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL + 1; i++) {
        hw.intervals[i].min = 0;
        hw.intervals[i].max = ~0U;
    }

    struct snd_mask *m_acc = &hw.masks[SNDRV_PCM_HW_PARAM_ACCESS - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    struct snd_mask *m_fmt = &hw.masks[SNDRV_PCM_HW_PARAM_FORMAT - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    struct snd_mask *m_sub = &hw.masks[SNDRV_PCM_HW_PARAM_SUBFORMAT - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    memset(m_acc, 0, sizeof(*m_acc));
    memset(m_fmt, 0, sizeof(*m_fmt));
    memset(m_sub, 0, sizeof(*m_sub));
    mask_set(m_acc, SNDRV_PCM_ACCESS_RW_INTERLEAVED);
    mask_set(m_fmt, SNDRV_PCM_FORMAT_S16_LE);
    mask_set(m_sub, SNDRV_PCM_SUBFORMAT_STD);

    interval_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_CHANNELS - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], 2);
    interval_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_RATE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], SAMPLE_RATE);
    interval_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_PERIOD_SIZE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], FFT_N);
    interval_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_BUFFER_SIZE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], 3072);
    hw.rmask = ~0U;

    if (ioctl(fd, SNDRV_PCM_IOCTL_HW_PARAMS, &hw) < 0) {
        log_msg("ALSA HW_PARAMS failed: %s", strerror(errno));
        close(fd);
        return -1;
    }

    struct snd_pcm_sw_params sw;
    memset(&sw, 0, sizeof(sw));
    sw.period_step = 1;
    sw.avail_min = FFT_N;
    sw.start_threshold = 1;
    sw.stop_threshold = 3072;
    sw.boundary = 3072;
    if (ioctl(fd, SNDRV_PCM_IOCTL_SW_PARAMS, &sw) < 0 ||
        ioctl(fd, SNDRV_PCM_IOCTL_PREPARE) < 0 ||
        ioctl(fd, SNDRV_PCM_IOCTL_START) < 0) {
        log_msg("ALSA start failed: %s", strerror(errno));
        close(fd);
        return -1;
    }

    log_msg("ALSA loopback opened & started: %s (%d Hz, 2ch, S16_LE)", PCM_DEV, SAMPLE_RATE);
    return fd;
}

static void init_band_bins(int b_start[MATRIX_W], int b_end[MATRIX_W]) {
    float f_min = 60.0f, f_max = 12000.0f;
    for (int i = 0; i < MATRIX_W; i++) {
        float f0 = f_min * powf(f_max / f_min, (float)i / (float)MATRIX_W);
        float f1 = f_min * powf(f_max / f_min, (float)(i + 1) / (float)MATRIX_W);
        int k0 = (int)floorf(f0 * FFT_N / (float)SAMPLE_RATE);
        int k1 = (int)ceilf(f1 * FFT_N / (float)SAMPLE_RATE);
        if (k0 < 1) k0 = 1;
        if (k1 <= k0) k1 = k0 + 1;
        if (k1 >= FFT_N / 2) k1 = FFT_N / 2 - 1;
        b_start[i] = k0;
        b_end[i] = k1;
    }
}

static void decay_bands(void) {
    pthread_mutex_lock(&g_state.mtx);
    g_state.audio_sustained = 0;
    g_state.audio_rms *= 0.78f;
    for (int i = 0; i < MATRIX_W; i++) {
        g_state.bands[i] *= 0.78f;
        g_state.peaks[i] = fmaxf(g_state.peaks[i] - 0.12f, g_state.bands[i]);
    }
    pthread_mutex_unlock(&g_state.mtx);
}

static void update_bands_from_fft(const float re[FFT_N], const float im[FFT_N],
                                  const int b_start[MATRIX_W], const int b_end[MATRIX_W],
                                  float *agc_peak, int *logged_active, float rms, int sustained, uint64_t t) {
    float raw_b[MATRIX_W];
    float frame_max = 0.001f;
    for (int i = 0; i < MATRIX_W; i++) {
        float acc = 0.0f;
        int cnt = 0;
        for (int k = b_start[i]; k <= b_end[i]; k++) {
            acc += sqrtf(re[k] * re[k] + im[k] * im[k]) / (float)(FFT_N / 4);
            cnt++;
        }
        float avg = (cnt > 0) ? (acc / (float)cnt) : 0.0f;
        avg *= (1.0f + 0.06f * (float)i); /* gentle treble tilt */
        raw_b[i] = log1pf(avg * 18.0f);
        if (raw_b[i] > frame_max) frame_max = raw_b[i];
    }

    if (frame_max > *agc_peak) *agc_peak = *agc_peak * 0.65f + frame_max * 0.35f;
    else *agc_peak = *agc_peak * 0.992f + frame_max * 0.008f;
    if (*agc_peak < 0.12f) *agc_peak = 0.12f;

    if (!*logged_active) {
        *logged_active = 1;
        log_msg("ALSA audio active! rms=%.4f max_band=%.3f", rms, frame_max);
    }

    pthread_mutex_lock(&g_state.mtx);
    g_state.last_audio_ms = t;
    g_state.audio_sustained = sustained;
    g_state.audio_rms = rms;
    for (int i = 0; i < MATRIX_W; i++) {
        float v = clampf(raw_b[i] / *agc_peak, 0.0f, 1.0f);
        if (v > g_state.bands[i]) g_state.bands[i] = g_state.bands[i] * 0.25f + v * 0.75f;
        else g_state.bands[i] = g_state.bands[i] * 0.78f + v * 0.22f;
        if (g_state.bands[i] > g_state.peaks[i]) g_state.peaks[i] = g_state.bands[i];
        else g_state.peaks[i] = fmaxf(0.0f, g_state.peaks[i] - 0.018f);
    }
    pthread_mutex_unlock(&g_state.mtx);
}

void *audio_thread(void *arg) {
    (void)arg;
    const float *hann = fft_hann_window();
    int pcm_fd = -1, logged_active = 0, sus_cnt = 0;
    int16_t pcm_buf[FFT_N * 2];
    float re[FFT_N], im[FFT_N], agc_peak = 0.08f;
    int b_start[MATRIX_W], b_end[MATRIX_W];
    init_band_bins(b_start, b_end);

    while (g_running) {
        if (pcm_fd < 0) {
            pcm_fd = open_aloop_capture();
            if (pcm_fd < 0) { usleep(500000); continue; }
        }
        struct pollfd pfd = { .fd = pcm_fd, .events = POLLIN };
        int pr = poll(&pfd, 1, 50);
        if (pr == 0) { decay_bands(); continue; }
        if (pr < 0) { if (errno != EINTR) { close(pcm_fd); pcm_fd = -1; } continue; }
        if (pfd.revents & (POLLERR | POLLNVAL)) {
            ioctl(pcm_fd, SNDRV_PCM_IOCTL_PREPARE);
            ioctl(pcm_fd, SNDRV_PCM_IOCTL_START);
            usleep(20000);
            continue;
        }
        struct snd_xferi xf = { .result = 0, .buf = pcm_buf, .frames = FFT_N };
        if (ioctl(pcm_fd, SNDRV_PCM_IOCTL_READI_FRAMES, &xf) < 0) {
            if (errno == EAGAIN) { usleep(5000); continue; }
            if (errno == EPIPE || errno == ESTRPIPE) {
                ioctl(pcm_fd, SNDRV_PCM_IOCTL_PREPARE);
                ioctl(pcm_fd, SNDRV_PCM_IOCTL_START);
                continue;
            }
            close(pcm_fd); pcm_fd = -1; usleep(100000);
            continue;
        }
        if (xf.result <= 0) continue;

        double sum_sq = 0.0;
        for (int i = 0; i < FFT_N; i++) {
            float mono = ((float)pcm_buf[i * 2] + (float)pcm_buf[i * 2 + 1]) * (0.5f / 32768.0f);
            sum_sq += (double)mono * (double)mono;
            re[i] = mono * hann[i];
            im[i] = 0.0f;
        }
        float rms = sqrtf((float)(sum_sq / (double)FFT_N));
        if (rms < 0.0005f) { sus_cnt = 0; decay_bands(); continue; }
        if (sus_cnt < 50) sus_cnt++;
        fft_512(re, im);
        update_bands_from_fft(re, im, b_start, b_end, &agc_peak, &logged_active, rms, sus_cnt >= 40, now_ms());
    }
    if (pcm_fd >= 0) close(pcm_fd);
    return NULL;
}
