#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <linux/i2c-dev.h>
#include <linux/i2c.h>
#include <math.h>
#include <poll.h>
#include <sound/asound.h>
#include <stdint.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <time.h>
#include <unistd.h>

#define PI 3.14159265358979323846
#define FS 48000.0
#define N_BANDS 7
#define N_MICS 7
#define IN_CHS 8
#define LEAD_SILENCE 14400   /* 0.3s @ 48 kHz */
#define SWEEP_LEN    192000  /* 4.0s @ 48 kHz */
#define TAIL_SILENCE 24000   /* 0.5s @ 48 kHz */
#define TOTAL_FRAMES (LEAD_SILENCE + SWEEP_LEN + TAIL_SILENCE) /* 230400 */
#define N_FFT 262144         /* 2^18 */
#define N_GRID 96            /* dense solver grid 40 Hz .. 15 kHz */
#define N_PLOT 48            /* UI response plot grid */

#define SWEEP_F1 35.0
#define SWEEP_F2 16000.0
#define SWEEP_AMP 0.55
#define PDM_DEV "/dev/snd/pcmC0D1c"
#define PDM_CHS 16
#define PDM_PERIOD 3072
#define PDM_BUF 12288
#define CAP_FRAMES 249600 /* 5.2s @ 48 kHz */

#define CFG_DIR          "/data/adb/roomcal"
#define STATE_PATH       "/data/adb/roomcal/state.json"
#define MEASURE_PATH     "/data/adb/roomcal/measurement.json"
#define CUSTOM_PEQ_PATH  "/data/adb/roomcal/custom_peq.json"
#define LAST_CAP_PATH    "/data/adb/roomcal/last_cap.raw"
#define DIAG_LOG_PATH    "/data/adb/roomcal/last_diag.log"

#define AMP_WOOFER_SETTINGS "/sys/bus/i2c/drivers/sy6045s/2-002b/settings"
#define AMP_WOOFER_DEFAULT  "/sys/bus/i2c/drivers/sy6045s/2-002b/default_settings"
#define AMP_WOOFER_FW       "/vendor/lib/firmware/sy6045s-woofer-settings.txt"
#define AMP_TWEET_SETTINGS  "/sys/bus/i2c/drivers/sy6045s/2-002a/settings"
#define AMP_TWEET_DEFAULT   "/sys/bus/i2c/drivers/sy6045s/2-002a/default_settings"
#define AMP_TWEET_FW        "/vendor/lib/firmware/sy6045s-tweeters-settings.txt"

/* ---------- Data structures ---------- */
typedef struct {
    double b0, b1, b2, a1, a2; /* normalized by a0 */
} Biquad;

typedef struct {
    double freq;
    double gain_db;
    double q;
} PeqFilter;

typedef struct {
    int has_measurement;
    int active_mics;
    double snr_db;
    long timestamp;
    double freqs[N_PLOT];
    double measured_db[N_PLOT];
} Measurement;

typedef struct {
    int enabled;
    char mode[32];    /* stock, calibrated, wall, corner, desk, custom */
    char target[32];  /* balanced, flat, warm, clear */
    double headroom_db;
    PeqFilter filters[N_BANDS];
} RoomState;

/* ---------- Helpers ---------- */
static double clampd(double v, double lo, double hi) {
    if (v < lo) return lo;
    if (v > hi) return hi;
    return v;
}

static int valid_mode(const char *m) {
    return strcmp(m, "stock") == 0 || strcmp(m, "calibrated") == 0 ||
           strcmp(m, "wall") == 0 || strcmp(m, "corner") == 0 ||
           strcmp(m, "desk") == 0 || strcmp(m, "custom") == 0;
}

static int valid_target(const char *t) {
    return strcmp(t, "balanced") == 0 || strcmp(t, "flat") == 0 ||
           strcmp(t, "warm") == 0 || strcmp(t, "clear") == 0;
}

static void init_log_grid(double *arr, int n, double fmin, double fmax) {
    double ratio = fmax / fmin;
    for (int i = 0; i < n; i++) {
        double frac = (n > 1) ? ((double)i / (double)(n - 1)) : 0.0;
        arr[i] = fmin * pow(ratio, frac);
    }
}

static char *read_file_all(const char *path, size_t *out_len) {
    FILE *f = fopen(path, "rb");
    if (!f) return NULL;
    fseek(f, 0, SEEK_END);
    long sz = ftell(f);
    if (sz < 0 || sz > 2 * 1024 * 1024) {
        fclose(f);
        return NULL;
    }
    fseek(f, 0, SEEK_SET);
    char *buf = malloc((size_t)sz + 1);
    if (!buf) {
        fclose(f);
        return NULL;
    }
    size_t n = fread(buf, 1, (size_t)sz, f);
    fclose(f);
    buf[n] = '\0';
    if (out_len) *out_len = n;
    return buf;
}

static int write_file_atomic(const char *path, const char *data, size_t len) {
    mkdir(CFG_DIR, 0755);
    char tmp[256];
    snprintf(tmp, sizeof(tmp), "%s.tmp.%d", path, (int)getpid());
    int fd = open(tmp, O_WRONLY | O_CREAT | O_TRUNC, 0644);
    if (fd < 0) return -1;
    size_t off = 0;
    while (off < len) {
        ssize_t w = write(fd, data + off, len - off);
        if (w <= 0) {
            close(fd);
            unlink(tmp);
            return -1;
        }
        off += (size_t)w;
    }
    close(fd);
    if (rename(tmp, path) != 0) {
        unlink(tmp);
        return -1;
    }
    return 0;
}

/* ---------- Minimal JSON helpers ---------- */
static const char *json_find_val(const char *json, const char *key) {
    char pat[64];
    snprintf(pat, sizeof(pat), "\"%s\"", key);
    const char *p = json;
    while ((p = strstr(p, pat)) != NULL) {
        const char *q = p + strlen(pat);
        while (*q == ' ' || *q == '\t' || *q == '\r' || *q == '\n') q++;
        if (*q == ':') {
            q++;
            while (*q == ' ' || *q == '\t' || *q == '\r' || *q == '\n') q++;
            return q;
        }
        p += strlen(pat);
    }
    return NULL;
}

static int json_get_bool(const char *json, const char *key, int *out) {
    const char *p = json_find_val(json, key);
    if (!p) return 0;
    if (strncmp(p, "true", 4) == 0) { *out = 1; return 1; }
    if (strncmp(p, "false", 5) == 0) { *out = 0; return 1; }
    return 0;
}

static int json_get_double(const char *json, const char *key, double *out) {
    const char *p = json_find_val(json, key);
    if (!p) return 0;
    char *endp = NULL;
    double v = strtod(p, &endp);
    if (endp == p) return 0;
    *out = v;
    return 1;
}

static int json_get_long(const char *json, const char *key, long *out) {
    const char *p = json_find_val(json, key);
    if (!p) return 0;
    char *endp = NULL;
    long v = strtol(p, &endp, 10);
    if (endp == p) return 0;
    *out = v;
    return 1;
}

static int json_get_str(const char *json, const char *key, char *out, size_t sz) {
    const char *p = json_find_val(json, key);
    if (!p || *p != '"') return 0;
    p++;
    size_t i = 0;
    while (*p && *p != '"' && i + 1 < sz) {
        if (*p == '\\' && p[1]) p++;
        out[i++] = *p++;
    }
    out[i] = '\0';
    return 1;
}

static int json_get_double_array(const char *json, const char *key, double *arr, int max_n) {
    const char *p = json_find_val(json, key);
    if (!p || *p != '[') return 0;
    p++;
    int n = 0;
    while (*p && *p != ']' && n < max_n) {
        while (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n' || *p == ',') p++;
        if (*p == ']') break;
        char *endp = NULL;
        double v = strtod(p, &endp);
        if (endp == p) break;
        arr[n++] = v;
        p = endp;
    }
    return n;
}

/* ---------- Biquad Cookbook & SY6045S Q6.26 Encoder ---------- */
static Biquad biquad_identity(void) {
    Biquad b = { 1.0, 0.0, 0.0, 0.0, 0.0 };
    return b;
}

static Biquad biquad_peaking(double fc, double gain_db, double q) {
    if (fabs(gain_db) < 0.02 || fc < 20.0 || fc > FS * 0.45) {
        return biquad_identity();
    }
    q = clampd(q, 0.3, 10.0);
    double A = pow(10.0, gain_db / 40.0);
    double w0 = 2.0 * PI * fc / FS;
    double alpha = sin(w0) / (2.0 * q);
    double cs = cos(w0);

    double b0 = 1.0 + alpha * A;
    double b1 = -2.0 * cs;
    double b2 = 1.0 - alpha * A;
    double a0 = 1.0 + alpha / A;
    double a1 = -2.0 * cs;
    double a2 = 1.0 - alpha / A;

    Biquad out = { b0 / a0, b1 / a0, b2 / a0, a1 / a0, a2 / a0 };
    return out;
}

static double biquad_mag_db_one(const Biquad *bq, double freq) {
    double w = 2.0 * PI * freq / FS;
    double c1 = cos(w), s1 = -sin(w);
    double c2 = cos(2.0 * w), s2 = -sin(2.0 * w);
    double nr = bq->b0 + bq->b1 * c1 + bq->b2 * c2;
    double ni = bq->b1 * s1 + bq->b2 * s2;
    double dr = 1.0 + bq->a1 * c1 + bq->a2 * c2;
    double di = bq->a1 * s1 + bq->a2 * s2;
    double num = nr * nr + ni * ni;
    double den = dr * dr + di * di;
    if (den < 1e-18) den = 1e-18;
    double ratio = num / den;
    if (ratio < 1e-18) ratio = 1e-18;
    return 10.0 * log10(ratio);
}

static double peq_response_db(const PeqFilter *filters, int n, double freq) {
    double sum = 0.0;
    for (int i = 0; i < n; i++) {
        if (fabs(filters[i].gain_db) >= 0.02 && filters[i].freq >= 20.0) {
            Biquad bq = biquad_peaking(filters[i].freq, filters[i].gain_db, filters[i].q);
            sum += biquad_mag_db_one(&bq, freq);
        }
    }
    return sum;
}

static double compute_headroom_db(const PeqFilter *filters, int n) {
    double max_db = 0.0;
    for (int i = 0; i < 160; i++) {
        double f = 30.0 * pow(18000.0 / 30.0, (double)i / 159.0);
        double d = peq_response_db(filters, n, f);
        if (d > max_db) max_db = d;
    }
    return (max_db > 0.3) ? -max_db : 0.0;
}

static void append_fmt(char *buf, size_t sz, size_t *pos, const char *fmt, ...) {
    if (!buf || !pos || *pos + 1 >= sz) return;
    va_list ap;
    va_start(ap, fmt);
    int n = vsnprintf(buf + *pos, sz - *pos, fmt, ap);
    va_end(ap);
    if (n > 0) *pos += ((size_t)n < sz - *pos) ? (size_t)n : (sz - 1 - *pos);
}

static void format_sy6045_biquad_line(char *out, size_t out_sz, uint8_t i2c_addr_byte,
                                      uint8_t reg, const Biquad *bq, uint32_t *csum) {
    /* SY6045S order: [-a2, -a1, b2, b1, b0], signed 32-bit big-endian Q6.26 (1.0 = 0x04000000) */
    double words[5] = { -bq->a2, -bq->a1, bq->b2, bq->b1, bq->b0 };
    size_t pos = 0;
    append_fmt(out, out_sz, &pos, "w %02X %02X", i2c_addr_byte, reg);
    for (int i = 0; i < 5; i++) {
        double clamped = clampd(words[i], -31.9999, 31.9999);
        int64_t q = llround(clamped * 67108864.0);
        uint32_t u = (uint32_t)(int32_t)q;
        if (csum) *csum ^= u;
        append_fmt(out, out_sz, &pos, " %02X %02X %02X %02X",
                   (u >> 24) & 0xFF, (u >> 16) & 0xFF, (u >> 8) & 0xFF, u & 0xFF);
    }
    append_fmt(out, out_sz, &pos, "\n");
}

static int write_sysfs_once(const char *path, const char *buf, size_t len) {
    int fd = open(path, O_WRONLY);
    if (fd < 0) return -1;
    ssize_t w = write(fd, buf, len);
    int err = errno;
    close(fd);
    if (w != (ssize_t)len) {
        errno = (w < 0) ? err : EIO;
        return -1;
    }
    return 0;
}

static int read_i2c_reg8(int bus, uint8_t addr7, uint8_t reg, uint8_t *out) {
    char dev[32];
    snprintf(dev, sizeof(dev), "/dev/i2c-%d", bus);
    int fd = open(dev, O_RDWR);
    if (fd < 0) return -1;

    uint8_t wbuf[1] = { reg };
    uint8_t rbuf[1] = { 0 };
    struct i2c_msg msgs[2] = {
        { .addr = addr7, .flags = 0,        .len = 1, .buf = wbuf },
        { .addr = addr7, .flags = I2C_M_RD, .len = 1, .buf = rbuf },
    };
    struct i2c_rdwr_ioctl_data rdwr = { .msgs = msgs, .nmsgs = 2 };
    if (ioctl(fd, I2C_RDWR, &rdwr) >= 0) {
        close(fd);
        *out = rbuf[0];
        return 0;
    }

    int rc = -1;
    if (ioctl(fd, I2C_SLAVE_FORCE, addr7) >= 0) {
        if (write(fd, &reg, 1) == 1 && read(fd, rbuf, 1) == 1) {
            *out = rbuf[0];
            rc = 0;
        }
    }
    close(fd);
    return rc;
}

static int write_sysfs_blob(const char *path, const char *buf, size_t len) {
    const size_t max_chunk = 3500; /* safe margin below Linux sysfs PAGE_SIZE (4096) */
    if (len <= max_chunk) {
        return write_sysfs_once(path, buf, len);
    }
    size_t off = 0;
    while (off < len) {
        size_t rem = len - off;
        size_t chunk = (rem <= max_chunk) ? rem : max_chunk;
        if (rem > max_chunk) {
            size_t nl = chunk;
            while (nl > 0 && buf[off + nl - 1] != '\n') nl--;
            if (nl == 0) {
                errno = EINVAL;
                return -1;
            }
            chunk = nl;
        }
        if (write_sysfs_once(path, buf + off, chunk) != 0) return -1;
        off += chunk;
    }
    return 0;
}

static int xor_factory_biquad_line(const char *hex_part, uint32_t *csum) {
    uint8_t bytes[20];
    const char *q = hex_part;
    for (int i = 0; i < 20; i++) {
        while (*q == ' ' || *q == '\t') q++;
        unsigned int b = 0;
        int n = 0;
        if (sscanf(q, "%2x%n", &b, &n) != 1 || n <= 0) return -1;
        bytes[i] = (uint8_t)b;
        q += n;
    }
    for (int w = 0; w < 5; w++) {
        uint32_t u = ((uint32_t)bytes[w * 4] << 24) |
                     ((uint32_t)bytes[w * 4 + 1] << 16) |
                     ((uint32_t)bytes[w * 4 + 2] << 8) |
                     (uint32_t)bytes[w * 4 + 3];
        *csum ^= u;
    }
    return 0;
}

static int append_blob(char *blob, size_t blob_sz, int *pos, const char *s) {
    size_t slen = strlen(s);
    if ((size_t)(*pos) + slen + 1 > blob_sz) {
        errno = ENOBUFS;
        return -1;
    }
    memcpy(blob + *pos, s, slen);
    *pos += (int)slen;
    blob[*pos] = '\0';
    return 0;
}

static int apply_biquads_to_amp(const char *settings_path, const char *fw_path,
                                uint8_t i2c_byte, uint8_t first_reg, uint8_t last_reg,
                                const Biquad *bqs, int nbqs) {
    uint8_t saved_vol = 0xD1;
    uint8_t saved_mute = 0x00;
    uint8_t addr7 = (uint8_t)(i2c_byte >> 1);
    if (read_i2c_reg8(2, addr7, 0x07, &saved_vol) != 0) {
        saved_vol = 0xD1;
    }
    if (read_i2c_reg8(2, addr7, 0x06, &saved_mute) != 0) {
        saved_mute = 0x00;
    }

    FILE *fp = fopen(fw_path, "r");
    if (!fp) {
        fprintf(stderr, "roomcal failed to open %s: %s\n", fw_path, strerror(errno));
        return -1;
    }

    char init_blob[2048];
    char eq_blob[6144];
    init_blob[0] = '\0';
    eq_blob[0] = '\0';
    int init_pos = 0;
    int eq_pos = 0;
    int in_eq_block = 0;
    int saw_end = 0;
    int saw_9a = 0, saw_9c = 0;
    int biquad_count = 0;
    uint32_t csum = 0;
    char raw[512];

    while (fgets(raw, sizeof(raw), fp) != NULL) {
        size_t len = strlen(raw);
        while (len > 0 && (raw[len - 1] == '\n' || raw[len - 1] == '\r' ||
                           raw[len - 1] == ' ' || raw[len - 1] == '\t')) {
            raw[--len] = '\0';
        }
        char *p = raw;
        while (*p == ' ' || *p == '\t') p++;
        if (*p == '\0' || *p == '#') continue;
        if (p[0] != 'w' || (p[1] != ' ' && p[1] != '\t')) continue;

        unsigned int addr = 0, reg = 0;
        int consumed = 0;
        if (sscanf(p, "w %x %x%n", &addr, &reg, &consumed) != 2) continue;

        unsigned int first_val = 0;
        int has_val = (sscanf(p + consumed, "%x", &first_val) == 1);

        if (!in_eq_block) {
            if (reg == 0x06 && has_val && first_val == 0x08) {
                in_eq_block = 1;
            } else {
                if (reg == 0x0F) continue; /* reset issued separately with 25ms sleep */
                char line[256];
                snprintf(line, sizeof(line), "%s\n", p);
                if (append_blob(init_blob, sizeof(init_blob), &init_pos, line) != 0) {
                    fprintf(stderr, "roomcal init_blob overflow for %s\n", settings_path);
                    fclose(fp);
                    return -1;
                }
                continue;
            }
        }

        char line[256];
        if (!saw_end && reg >= 0x2F && reg < first_reg) {
            if (xor_factory_biquad_line(p + consumed, &csum) != 0) {
                fprintf(stderr, "roomcal bad factory biquad reg 0x%02X in %s\n", reg, fw_path);
                fclose(fp);
                return -1;
            }
            snprintf(line, sizeof(line), "%s\n", p);
            biquad_count++;
        } else if (!saw_end && reg >= first_reg && reg <= last_reg) {
            int slot = (int)(reg - first_reg);
            Biquad bq = (slot < nbqs) ? bqs[slot] : biquad_identity();
            format_sy6045_biquad_line(line, sizeof(line), i2c_byte, (uint8_t)reg, &bq, &csum);
            biquad_count++;
        } else if (!saw_end && (reg == 0x9A || reg == 0x9C)) {
            snprintf(line, sizeof(line), "w %02X %02X %02X %02X %02X %02X\n",
                     i2c_byte, reg,
                     (csum >> 24) & 0xFF, (csum >> 16) & 0xFF,
                     (csum >> 8) & 0xFF, csum & 0xFF);
            if (reg == 0x9A) saw_9a = 1;
            if (reg == 0x9C) saw_9c = 1;
        } else if (saw_end && reg == 0x07) {
            snprintf(line, sizeof(line), "w %02X 07 %02X\n", i2c_byte, saved_vol);
        } else if (saw_end && reg == 0x06) {
            snprintf(line, sizeof(line), "w %02X 06 %02X\n", i2c_byte, saved_mute);
        } else {
            snprintf(line, sizeof(line), "%s\n", p);
        }

        if (append_blob(eq_blob, sizeof(eq_blob), &eq_pos, line) != 0) {
            fprintf(stderr, "roomcal eq_blob overflow for %s\n", settings_path);
            fclose(fp);
            return -1;
        }

        if (reg == 0x03 && has_val && first_val == 0x5E) {
            saw_end = 1;
        }
    }
    fclose(fp);

    if (init_pos <= 0 || !in_eq_block || !saw_end || !saw_9a || !saw_9c || biquad_count != 18) {
        fprintf(stderr, "roomcal incomplete FW in %s (init=%d in=%d end=%d 9a=%d 9c=%d bqs=%d)\n",
                fw_path, init_pos, in_eq_block, saw_end, saw_9a, saw_9c, biquad_count);
        return -1;
    }

    if (eq_pos >= 3800) {
        fprintf(stderr, "roomcal eq_blob too large (%d bytes) for single sysfs write\n", eq_pos);
        return -1;
    }

    char rst[32];
    int rst_len = snprintf(rst, sizeof(rst), "w %02X 0F 01\n", i2c_byte);
    if (write_sysfs_blob(settings_path, rst, (size_t)rst_len) != 0) {
        fprintf(stderr, "roomcal reset write failed for %s: %s\n", settings_path, strerror(errno));
        return -1;
    }
    usleep(25000);
    if (write_sysfs_blob(settings_path, init_blob, (size_t)init_pos) != 0) {
        fprintf(stderr, "roomcal init write failed for %s: %s\n", settings_path, strerror(errno));
        return -1;
    }
    if (write_sysfs_blob(settings_path, eq_blob, (size_t)eq_pos) != 0) {
        fprintf(stderr, "roomcal eq write failed for %s: %s\n", settings_path, strerror(errno));
        return -1;
    }

    fprintf(stderr, "roomcal amp 0x%02X vol=0x%02X csum=0x%08X init=%d eq=%d\n",
            i2c_byte, saved_vol, csum, init_pos, eq_pos);
    return 0;
}

static int apply_filters_to_hardware(const PeqFilter *filters, int enabled, double *out_headroom_db) {
    Biquad woofer_bqs[7];
    Biquad tweet_bqs[9];
    for (int i = 0; i < 7; i++) woofer_bqs[i] = biquad_identity();
    for (int i = 0; i < 9; i++) tweet_bqs[i] = biquad_identity();

    double headroom = 0.0;
    if (enabled) {
        headroom = compute_headroom_db(filters, N_BANDS);
        double gain_lin = (headroom < -0.05) ? pow(10.0, headroom / 20.0) : 1.0;
        for (int i = 0; i < N_BANDS; i++) {
            Biquad bq = biquad_peaking(filters[i].freq, filters[i].gain_db, filters[i].q);
            if (i == 0 && gain_lin < 0.999) {
                bq.b0 *= gain_lin;
                bq.b1 *= gain_lin;
                bq.b2 *= gain_lin;
            }
            /* Phase-coherent dual-amp mapping: identical filters in both amps */
            woofer_bqs[i] = bq;
            tweet_bqs[i] = bq;
        }
    }
    if (out_headroom_db) *out_headroom_db = headroom;

    int rc1 = apply_biquads_to_amp(AMP_WOOFER_SETTINGS, AMP_WOOFER_FW, 0x56, 0x3A, 0x40, woofer_bqs, 7);
    int rc2 = apply_biquads_to_amp(AMP_TWEET_SETTINGS,  AMP_TWEET_FW,  0x54, 0x38, 0x40, tweet_bqs,  9);
    if (rc1 != 0 || rc2 != 0) return -1;
    return 0;
}

static int reset_hardware_defaults(void) {
    int rc1 = write_sysfs_blob(AMP_WOOFER_DEFAULT, "1\n", 2);
    int rc2 = write_sysfs_blob(AMP_TWEET_DEFAULT, "1\n", 2);
    return (rc1 == 0 && rc2 == 0) ? 0 : -1;
}

/* ---------- Target curves & Presets ---------- */
static double target_curve_db(const char *target, double f) {
    double lf = log10(clampd(f, 30.0, 20000.0));
    double lf60 = log10(60.0);
    double lf1k = log10(1000.0);
    double lf10k = log10(10000.0);
    double t_low = clampd((lf1k - lf) / (lf1k - lf60), 0.0, 1.0);
    double t_hi  = clampd((lf - lf1k) / (lf10k - lf1k), 0.0, 1.0);

    if (strcmp(target, "flat") == 0) {
        return 0.0;
    } else if (strcmp(target, "warm") == 0) {
        return 3.0 * t_low - 2.5 * t_hi;
    } else if (strcmp(target, "clear") == 0) {
        /* -1.5 dB @ 80 Hz -> +1.0 dB @ 2.5 kHz -> 0.0 dB @ 10 kHz */
        double lf80 = log10(80.0);
        double lf25 = log10(2500.0);
        if (lf < lf1k) {
            return -1.5 * clampd((lf1k - lf) / (lf1k - lf80), 0.0, 1.0);
        } else if (lf < lf25) {
            return 1.0 * ((lf - lf1k) / (lf25 - lf1k));
        } else {
            return 1.0 * (1.0 - clampd((lf - lf25) / (lf10k - lf25), 0.0, 1.0));
        }
    } else {
        /* "balanced": natural Harman-like in-room curve */
        return 1.5 * t_low - 1.5 * t_hi;
    }
}

static void clear_filters(PeqFilter *f) {
    static const double def_f[N_BANDS] = { 63, 125, 250, 500, 1200, 3000, 7000 };
    for (int i = 0; i < N_BANDS; i++) {
        f[i].freq = def_f[i];
        f[i].gain_db = 0.0;
        f[i].q = 1.4;
    }
}

static void load_preset_filters(const char *mode, PeqFilter *f) {
    clear_filters(f);
    if (strcmp(mode, "wall") == 0) {
        f[0] = (PeqFilter){ 110.0, -3.5, 1.4 };
        f[1] = (PeqFilter){ 220.0, -2.0, 1.6 };
        f[2] = (PeqFilter){ 2800.0, 0.8, 0.9 };
    } else if (strcmp(mode, "corner") == 0) {
        f[0] = (PeqFilter){ 90.0,  -5.5, 1.3 };
        f[1] = (PeqFilter){ 180.0, -3.5, 1.5 };
        f[2] = (PeqFilter){ 320.0, -1.8, 1.4 };
        f[3] = (PeqFilter){ 3000.0, 1.0, 0.9 };
    } else if (strcmp(mode, "desk") == 0) {
        f[0] = (PeqFilter){ 65.0,   1.2, 1.2 };
        f[1] = (PeqFilter){ 165.0, -3.5, 2.2 };
        f[2] = (PeqFilter){ 340.0, -1.5, 1.8 };
    } else if (strcmp(mode, "custom") == 0) {
        size_t len = 0;
        char *json = read_file_all(CUSTOM_PEQ_PATH, &len);
        if (!json) return;
        const char *arr = json_find_val(json, "filters");
        if (!arr) arr = strchr(json, '[');
        if (arr && *arr == '[') {
            const char *p = arr + 1;
            int idx = 0;
            while (*p && *p != ']' && idx < N_BANDS) {
                const char *obj = strchr(p, '{');
                const char *close_arr = strchr(p, ']');
                if (!obj || (close_arr && obj > close_arr)) break;
                const char *end_obj = strchr(obj, '}');
                if (!end_obj) break;
                size_t olen = (size_t)(end_obj - obj + 1);
                char *tmp = malloc(olen + 1);
                if (tmp) {
                    memcpy(tmp, obj, olen);
                    tmp[olen] = '\0';
                    double fq = 0, gn = 0, qv = 1.4;
                    if (json_get_double(tmp, "freq", &fq) && json_get_double(tmp, "gain", &gn)) {
                        json_get_double(tmp, "q", &qv);
                        f[idx].freq = clampd(fq, 30.0, 16000.0);
                        f[idx].gain_db = clampd(gn, -12.0, 6.0);
                        f[idx].q = clampd(qv, 0.3, 10.0);
                        idx++;
                    }
                    free(tmp);
                }
                p = end_obj + 1;
            }
        }
        free(json);
    }
}

/* ---------- Radix-2 In-Place FFT ---------- */
static void fft_rad2(double *re, double *im, int n, int inverse) {
    int j = 0;
    for (int i = 0; i < n; i++) {
        if (i < j) {
            double tr = re[i], ti = im[i];
            re[i] = re[j]; im[i] = im[j];
            re[j] = tr;    im[j] = ti;
        }
        int m = n >> 1;
        while (m >= 1 && j >= m) {
            j -= m;
            m >>= 1;
        }
        j += m;
    }
    double sign = inverse ? 1.0 : -1.0;
    for (int len = 2; len <= n; len <<= 1) {
        int half = len >> 1;
        double ang = sign * 2.0 * PI / (double)len;
        double wpr = cos(ang);
        double wpi = sin(ang);
        for (int k = 0; k < n; k += len) {
            double wr = 1.0, wi = 0.0;
            for (int i = 0; i < half; i++) {
                int i1 = k + i;
                int i2 = i1 + half;
                double tr = wr * re[i2] - wi * im[i2];
                double ti = wr * im[i2] + wi * re[i2];
                re[i2] = re[i1] - tr;
                im[i2] = im[i1] - ti;
                re[i1] += tr;
                im[i1] += ti;
                double nwr = wr * wpr - wi * wpi;
                wi = wr * wpi + wi * wpr;
                wr = nwr;
            }
        }
    }
    if (inverse) {
        double inv_n = 1.0 / (double)n;
        for (int i = 0; i < n; i++) {
            re[i] *= inv_n;
            im[i] *= inv_n;
        }
    }
}

/* ---------- 7-Band Parametric EQ Optimizer ---------- */
static void interp_measurement(const Measurement *m, const double *freqs, double *out, int n) {
    for (int i = 0; i < n; i++) {
        double f = freqs[i];
        if (f <= m->freqs[0]) {
            out[i] = m->measured_db[0];
        } else if (f >= m->freqs[N_PLOT - 1]) {
            out[i] = m->measured_db[N_PLOT - 1];
        } else {
            int k = 0;
            while (k + 1 < N_PLOT && m->freqs[k + 1] < f) k++;
            double lf0 = log10(m->freqs[k]);
            double lf1 = log10(m->freqs[k + 1]);
            double t = (log10(f) - lf0) / (lf1 - lf0);
            out[i] = m->measured_db[k] * (1.0 - t) + m->measured_db[k + 1] * t;
        }
    }
}

static double solver_weight(double f) {
    if (f < 45.0 || f > 10000.0) return 0.0;
    if (f <= 450.0) return 1.8;
    if (f <= 4000.0) return 1.0;
    return 0.5;
}

static double eval_cost(const double *freqs, const double *desired, const double *eq_resp, int n) {
    double sum = 0.0;
    for (int i = 0; i < n; i++) {
        double w = solver_weight(freqs[i]);
        if (w <= 0.0) continue;
        double e = desired[i] - eq_resp[i];
        sum += w * e * e;
    }
    return sum;
}

static int cmp_peq_freq(const void *a, const void *b) {
    const PeqFilter *fa = (const PeqFilter *)a;
    const PeqFilter *fb = (const PeqFilter *)b;
    if (fa->freq < fb->freq) return -1;
    if (fa->freq > fb->freq) return 1;
    return 0;
}

static void solve_peq_for_target(const Measurement *m, const char *target, PeqFilter *out_filters) {
    clear_filters(out_filters);
    if (!m->has_measurement) return;

    double freqs[N_GRID];
    double meas[N_GRID];
    double desired[N_GRID];
    double cur_eq[N_GRID];
    init_log_grid(freqs, N_GRID, 40.0, 15000.0);
    interp_measurement(m, freqs, meas, N_GRID);

    for (int i = 0; i < N_GRID; i++) {
        double tgt = target_curve_db(target, freqs[i]);
        desired[i] = tgt - meas[i];
        /* Never chase extreme deep nulls with boost */
        if (desired[i] > 5.0) desired[i] = 5.0;
        if (desired[i] < -12.0) desired[i] = -12.0;
        cur_eq[i] = 0.0;
    }

    static const double q_cands[6] = { 0.85, 1.2, 1.7, 2.4, 3.3, 4.3 };

    /* Greedy initialization */
    for (int b = 0; b < N_BANDS; b++) {
        double best_cost = eval_cost(freqs, desired, cur_eq, N_GRID);
        PeqFilter best = { 100.0, 0.0, 1.4 };

        for (int fi = 0; fi < N_GRID; fi++) {
            double fc = freqs[fi];
            if (fc < 45.0 || fc > 10000.0) continue;
            double rem = desired[fi] - cur_eq[fi];
            if (fabs(rem) < 0.35) continue;

            double g = clampd(rem, -9.0, 3.0);
            int max_q_idx = (g > 0.0) ? 2 : 5; /* cap boost Q <= 2.0 */
            for (int qi = 0; qi <= max_q_idx; qi++) {
                double q = q_cands[qi];
                Biquad bq = biquad_peaking(fc, g, q);
                double cand_eq[N_GRID];
                for (int i = 0; i < N_GRID; i++) {
                    cand_eq[i] = cur_eq[i] + biquad_mag_db_one(&bq, freqs[i]);
                }
                double c = eval_cost(freqs, desired, cand_eq, N_GRID);
                if (c < best_cost) {
                    best_cost = c;
                    best.freq = fc;
                    best.gain_db = g;
                    best.q = q;
                }
            }
        }
        out_filters[b] = best;
        if (fabs(best.gain_db) >= 0.05) {
            Biquad bq = biquad_peaking(best.freq, best.gain_db, best.q);
            for (int i = 0; i < N_GRID; i++) {
                cur_eq[i] += biquad_mag_db_one(&bq, freqs[i]);
            }
        }
    }

    /* 3 coordinate-descent polish passes */
    for (int pass = 0; pass < 3; pass++) {
        for (int b = 0; b < N_BANDS; b++) {
            /* Subtract band b from cur_eq */
            double base_eq[N_GRID];
            Biquad old_bq = biquad_peaking(out_filters[b].freq, out_filters[b].gain_db, out_filters[b].q);
            for (int i = 0; i < N_GRID; i++) {
                base_eq[i] = cur_eq[i] - biquad_mag_db_one(&old_bq, freqs[i]);
            }

            double best_cost = eval_cost(freqs, desired, cur_eq, N_GRID);
            PeqFilter best = out_filters[b];

            for (int fi = 0; fi < N_GRID; fi++) {
                double fc = freqs[fi];
                if (fc < 45.0 || fc > 10000.0) continue;
                double rem = desired[fi] - base_eq[fi];
                double g_lo = clampd(rem - 1.5, -9.0, 3.0);
                double g_hi = clampd(rem + 1.5, -9.0, 3.0);
                double g_list[3] = { g_lo, clampd(rem, -9.0, 3.0), g_hi };
                for (int gi = 0; gi < 3; gi++) {
                    double g = g_list[gi];
                    int max_q_idx = (g > 0.0) ? 2 : 5;
                    for (int qi = 0; qi <= max_q_idx; qi++) {
                        double q = q_cands[qi];
                        Biquad bq = biquad_peaking(fc, g, q);
                        double cand_eq[N_GRID];
                        for (int i = 0; i < N_GRID; i++) {
                            cand_eq[i] = base_eq[i] + biquad_mag_db_one(&bq, freqs[i]);
                        }
                        double c = eval_cost(freqs, desired, cand_eq, N_GRID);
                        if (c < best_cost) {
                            best_cost = c;
                            best.freq = fc;
                            best.gain_db = g;
                            best.q = q;
                        }
                    }
                }
            }
            out_filters[b] = best;
            Biquad new_bq = biquad_peaking(best.freq, best.gain_db, best.q);
            for (int i = 0; i < N_GRID; i++) {
                cur_eq[i] = base_eq[i] + biquad_mag_db_one(&new_bq, freqs[i]);
            }
        }
    }

    /* Round nicely for UI readability and sort by frequency */
    for (int b = 0; b < N_BANDS; b++) {
        out_filters[b].freq = round(out_filters[b].freq);
        out_filters[b].gain_db = round(out_filters[b].gain_db * 10.0) / 10.0;
        out_filters[b].q = round(out_filters[b].q * 100.0) / 100.0;
        if (fabs(out_filters[b].gain_db) < 0.25) out_filters[b].gain_db = 0.0;
    }
    qsort(out_filters, N_BANDS, sizeof(PeqFilter), cmp_peq_freq);
}

/* ---------- Measurement & State persistence ---------- */
static void load_measurement(Measurement *m) {
    memset(m, 0, sizeof(*m));
    init_log_grid(m->freqs, N_PLOT, 40.0, 15000.0);
    char *json = read_file_all(MEASURE_PATH, NULL);
    if (!json) return;
    int has = 0;
    json_get_bool(json, "hasMeasurement", &has);
    if (has) {
        double fq[N_PLOT], md[N_PLOT];
        int nf = json_get_double_array(json, "freqs", fq, N_PLOT);
        int nm = json_get_double_array(json, "measuredDb", md, N_PLOT);
        if (nf == N_PLOT && nm == N_PLOT) {
            m->has_measurement = 1;
            memcpy(m->freqs, fq, sizeof(fq));
            memcpy(m->measured_db, md, sizeof(md));
            double am = 0.0;
            if (json_get_double(json, "activeMics", &am)) m->active_mics = (int)am;
            json_get_double(json, "snrDb", &m->snr_db);
            json_get_long(json, "timestamp", &m->timestamp);
        }
    }
    free(json);
}

static int save_measurement(const Measurement *m) {
    char buf[4096];
    size_t pos = 0;
    append_fmt(buf, sizeof(buf), &pos,
               "{\"hasMeasurement\":%s,\"activeMics\":%d,\"snrDb\":%.1f,\"timestamp\":%ld,\"freqs\":[",
               m->has_measurement ? "true" : "false", m->active_mics, m->snr_db, m->timestamp);
    for (int i = 0; i < N_PLOT; i++) {
        append_fmt(buf, sizeof(buf), &pos, "%s%.1f", i ? "," : "", m->freqs[i]);
    }
    append_fmt(buf, sizeof(buf), &pos, "],\"measuredDb\":[");
    for (int i = 0; i < N_PLOT; i++) {
        append_fmt(buf, sizeof(buf), &pos, "%s%.2f", i ? "," : "", m->measured_db[i]);
    }
    append_fmt(buf, sizeof(buf), &pos, "]}\n");
    return write_file_atomic(MEASURE_PATH, buf, pos);
}

static void init_default_state(RoomState *s) {
    memset(s, 0, sizeof(*s));
    s->enabled = 0;
    snprintf(s->mode, sizeof(s->mode), "%s", "stock");
    snprintf(s->target, sizeof(s->target), "%s", "balanced");
    s->headroom_db = 0.0;
    clear_filters(s->filters);
}

static void load_state(RoomState *s) {
    init_default_state(s);
    char *json = read_file_all(STATE_PATH, NULL);
    if (!json) return;
    json_get_bool(json, "enabled", &s->enabled);
    char tmp[32];
    if (json_get_str(json, "mode", tmp, sizeof(tmp)) && valid_mode(tmp)) snprintf(s->mode, sizeof(s->mode), "%s", tmp);
    if (json_get_str(json, "target", tmp, sizeof(tmp)) && valid_target(tmp)) snprintf(s->target, sizeof(s->target), "%s", tmp);
    json_get_double(json, "headroomDb", &s->headroom_db);

    const char *arr = json_find_val(json, "filters");
    if (arr && *arr == '[') {
        const char *p = arr + 1;
        int idx = 0;
        while (*p && *p != ']' && idx < N_BANDS) {
            const char *obj = strchr(p, '{');
            const char *close_arr = strchr(p, ']');
            if (!obj || (close_arr && obj > close_arr)) break;
            const char *end_obj = strchr(obj, '}');
            if (!end_obj) break;
            size_t olen = (size_t)(end_obj - obj + 1);
            char *ob = malloc(olen + 1);
            if (ob) {
                memcpy(ob, obj, olen);
                ob[olen] = '\0';
                double fq = 0, gn = 0, qv = 1.4;
                if (json_get_double(ob, "freq", &fq) && json_get_double(ob, "gain", &gn)) {
                    json_get_double(ob, "q", &qv);
                    s->filters[idx].freq = fq;
                    s->filters[idx].gain_db = gn;
                    s->filters[idx].q = qv;
                }
                free(ob);
            }
            idx++;
            p = end_obj + 1;
        }
    }
    free(json);
}

static int format_state_json(const RoomState *s, const Measurement *m, char *buf, size_t sz) {
    size_t pos = 0;
    append_fmt(buf, sz, &pos,
               "{\"ok\":true,\"enabled\":%s,\"mode\":\"%s\",\"target\":\"%s\","
               "\"headroomDb\":%.2f,\"hasMeasurement\":%s,\"activeMics\":%d,"
               "\"snrDb\":%.1f,\"timestamp\":%ld,\"filters\":[",
               s->enabled ? "true" : "false", s->mode, s->target,
               s->headroom_db, m->has_measurement ? "true" : "false",
               m->active_mics, m->snr_db, m->timestamp);

    for (int i = 0; i < N_BANDS; i++) {
        append_fmt(buf, sz, &pos,
                   "%s{\"freq\":%.0f,\"gain\":%.1f,\"q\":%.2f}",
                   i ? "," : "", s->filters[i].freq, s->filters[i].gain_db, s->filters[i].q);
    }
    append_fmt(buf, sz, &pos, "],\"freqs\":[");
    for (int i = 0; i < N_PLOT; i++) {
        append_fmt(buf, sz, &pos, "%s%.1f", i ? "," : "", m->freqs[i]);
    }
    append_fmt(buf, sz, &pos, "],\"targetDb\":[");
    for (int i = 0; i < N_PLOT; i++) {
        append_fmt(buf, sz, &pos, "%s%.2f", i ? "," : "",
                   target_curve_db(s->target, m->freqs[i]));
    }
    append_fmt(buf, sz, &pos, "],\"eqDb\":[");
    double eq_vals[N_PLOT];
    for (int i = 0; i < N_PLOT; i++) {
        eq_vals[i] = peq_response_db(s->filters, N_BANDS, m->freqs[i]);
        append_fmt(buf, sz, &pos, "%s%.2f", i ? "," : "", eq_vals[i]);
    }
    append_fmt(buf, sz, &pos, "],\"beforeDb\":[");
    for (int i = 0; i < N_PLOT; i++) {
        append_fmt(buf, sz, &pos, "%s%.2f", i ? "," : "",
                   m->has_measurement ? m->measured_db[i] : 0.0);
    }
    append_fmt(buf, sz, &pos, "],\"afterDb\":[");
    for (int i = 0; i < N_PLOT; i++) {
        double v = m->has_measurement ? (m->measured_db[i] + eq_vals[i]) : eq_vals[i];
        append_fmt(buf, sz, &pos, "%s%.2f", i ? "," : "", v);
    }
    append_fmt(buf, sz, &pos, "]}\n");
    return (int)pos;
}

static int save_and_print_state(const RoomState *s, const Measurement *m) {
    char buf[8192];
    int n = format_state_json(s, m, buf, sizeof(buf));
    write_file_atomic(STATE_PATH, buf, (size_t)n);
    fputs(buf, stdout);
    return 0;
}

/* ---------- Farina Log-Sweep Deconvolution ---------- */
static int cmp_double(const void *a, const void *b) {
    double da = *(const double *)a, db = *(const double *)b;
    return (da < db) ? -1 : (da > db ? 1 : 0);
}

static int analyze_capture(const char *cap_path, const char *target) {
    FILE *f = fopen(cap_path, "rb");
    if (!f) {
        printf("{\"ok\":false,\"error\":\"Cannot open capture file\"}\n");
        return 1;
    }
    fseek(f, 0, SEEK_END);
    long sz = ftell(f);
    fseek(f, 0, SEEK_SET);
    long avail_frames = sz / (long)(IN_CHS * sizeof(int16_t));
    if (avail_frames < LEAD_SILENCE + SWEEP_LEN / 2) {
        fclose(f);
        printf("{\"ok\":false,\"error\":\"Capture file too short (%ld frames)\"}\n", avail_frames);
        return 1;
    }
    if (avail_frames > N_FFT) avail_frames = N_FFT;

    int16_t *raw = malloc((size_t)avail_frames * IN_CHS * sizeof(int16_t));
    if (!raw) {
        fclose(f);
        printf("{\"ok\":false,\"error\":\"Out of memory\"}\n");
        return 1;
    }
    size_t got = fread(raw, sizeof(int16_t), (size_t)avail_frames * IN_CHS, f);
    fclose(f);
    long frames = (long)(got / IN_CHS);

    double *s_re = calloc(N_FFT, sizeof(double));
    double *s_im = calloc(N_FFT, sizeof(double));
    double *s_pow = calloc(N_FFT, sizeof(double));
    double *m_re = calloc(N_FFT, sizeof(double));
    double *m_im = calloc(N_FFT, sizeof(double));
    double *avg_pow = calloc(N_FFT / 2 + 1, sizeof(double));
    if (!s_re || !s_im || !s_pow || !m_re || !m_im || !avg_pow) {
        free(raw); free(s_re); free(s_im); free(s_pow); free(m_re); free(m_im); free(avg_pow);
        printf("{\"ok\":false,\"error\":\"FFT buffer alloc failed\"}\n");
        return 1;
    }

    /* Generate exact Farina analytic log sweep placed at LEAD_SILENCE */
    double T = (double)SWEEP_LEN / FS;
    double ln_ratio = log(SWEEP_F2 / SWEEP_F1);
    double L = T / ln_ratio;
    double K = T * 2.0 * PI * SWEEP_F1 / ln_ratio;
    int fade_n = (int)(0.10 * FS);
    for (int i = 0; i < SWEEP_LEN; i++) {
        double t = (double)i / FS;
        double env = 1.0;
        if (i < fade_n) env = 0.5 * (1.0 - cos(PI * (double)i / (double)fade_n));
        else if (i >= SWEEP_LEN - fade_n) {
            int r = SWEEP_LEN - 1 - i;
            env = 0.5 * (1.0 - cos(PI * (double)r / (double)fade_n));
        }
        s_re[LEAD_SILENCE + i] = SWEEP_AMP * env * sin(K * (exp(t / L) - 1.0));
    }

    fft_rad2(s_re, s_im, N_FFT, 0);
    double max_spow = 0.0;
    for (int k = 0; k < N_FFT; k++) {
        double p = s_re[k] * s_re[k] + s_im[k] * s_im[k];
        s_pow[k] = p;
        if (p > max_spow) max_spow = p;
    }
    double reg_inband = 1e-4 * max_spow;
    double reg_outband = 1e-1 * max_spow;

    int active_mics = 0;
    double snr_acc = 0.0;
    int pre_n = (int)(0.005 * FS);   /* 5ms pre-peak */
    int post_n = (int)(0.140 * FS);  /* 140ms post-peak */
    int fade_post = (int)(0.025 * FS);
    int skip_n = 14400;              /* skip first 300ms PDM startup transient */
    int noise_end = 24000;           /* quiet lead-in: 300ms..500ms */
    int sig_start = 40000;           /* active sweep: 0.83s..4.48s */
    int sig_end = 215000;
    FILE *diag = fopen(DIAG_LOG_PATH, "a");

    /* Check loopback reference (channel 7) to lock true acoustic playback latency */
    int ref_peak_idx = -1;
    {
        double prev_x = 0.0, prev_y = 0.0;
        double ref_sq = 0.0;
        int ref_cnt = 0;
        for (int n = 0; n < frames; n++) {
            double x = (double)raw[n * IN_CHS + 7] / 32768.0;
            double y = x - prev_x + 0.9985 * prev_y;
            prev_x = x;
            prev_y = y;
            m_re[n] = (n < skip_n) ? 0.0 : y;
            m_im[n] = 0.0;
            if (n >= sig_start && n < sig_end) {
                ref_sq += y * y;
                ref_cnt++;
            }
        }
        for (long n = frames; n < N_FFT; n++) {
            m_re[n] = 0.0;
            m_im[n] = 0.0;
        }
        double ref_rms = (ref_cnt > 0) ? sqrt(ref_sq / (double)ref_cnt) : 0.0;
        if (ref_rms > 0.001) {
            fft_rad2(m_re, m_im, N_FFT, 0);
            for (int k = 0; k < N_FFT; k++) {
                double mr = m_re[k], mi = m_im[k];
                double sr = s_re[k], si = s_im[k];
                m_re[k] = mr * sr + mi * si;
                m_im[k] = mi * sr - mr * si;
            }
            fft_rad2(m_re, m_im, N_FFT, 1);
            double max_a = 0.0;
            int idx = 0;
            for (int n = 0; n < N_FFT / 4; n++) {
                double a = fabs(m_re[n]);
                if (a > max_a) {
                    max_a = a;
                    idx = n;
                }
            }
            if (max_a > 0.0) ref_peak_idx = idx;
        }
        fprintf(stderr, "roomcal ref: rms=%.4f peak_idx=%d\n", ref_rms, ref_peak_idx);
        if (diag) fprintf(diag, "ref: rms=%.5f peak_idx=%d\n", ref_rms, ref_peak_idx);
    }

    for (int mic = 0; mic < N_MICS; mic++) {
        double prev_x = 0.0, prev_y = 0.0;
        double noise_sq = 0.0, sig_sq = 0.0;
        int n_noise = 0, n_sig = 0;
        for (int n = 0; n < frames; n++) {
            double x = (double)raw[n * IN_CHS + mic] / 32768.0;
            double y = x - prev_x + 0.9985 * prev_y;
            prev_x = x;
            prev_y = y;
            if (n < skip_n) {
                m_re[n] = 0.0;
            } else {
                m_re[n] = y;
                if (n < noise_end) {
                    noise_sq += y * y;
                    n_noise++;
                } else if (n >= sig_start && n < sig_end) {
                    sig_sq += y * y;
                    n_sig++;
                }
            }
            m_im[n] = 0.0;
        }
        for (long n = frames; n < N_FFT; n++) {
            m_re[n] = 0.0;
            m_im[n] = 0.0;
        }

        double sig_rms = (n_sig > 0) ? sqrt(sig_sq / (double)n_sig) : 0.0;
        double noise_rms = (n_noise > 0) ? sqrt(noise_sq / (double)n_noise) : 1e-7;
        if (noise_rms < 1e-7) noise_rms = 1e-7;
        double mic_snr = (sig_rms > 0.0) ? (20.0 * log10(sig_rms / noise_rms)) : -99.0;
        fprintf(stderr, "roomcal mic%d: sig=%.5f noise=%.5f snr=%.1f dB\n",
                mic, sig_rms, noise_rms, mic_snr);
        if (diag) fprintf(diag, "mic%d: sig=%.5f noise=%.5f snr=%.1f dB\n",
                          mic, sig_rms, noise_rms, mic_snr);
        if (sig_rms < 0.00015 || mic_snr < 6.0) continue; /* skip muted/dead/noisy mic */

        snr_acc += mic_snr;
        active_mics++;

        /* Frequency-domain regularized deconvolution */
        fft_rad2(m_re, m_im, N_FFT, 0);
        for (int k = 0; k < N_FFT; k++) {
            int bin = (k <= N_FFT / 2) ? k : (N_FFT - k);
            double f = (double)bin * FS / (double)N_FFT;
            double reg = (f >= SWEEP_F1 && f <= SWEEP_F2) ? reg_inband : reg_outband;
            double denom = s_pow[k] + reg;
            /* M(k) * conj(S(k)) / (|S(k)|^2 + reg) */
            double mr = m_re[k], mi = m_im[k];
            double sr = s_re[k], si = s_im[k];
            m_re[k] = (mr * sr + mi * si) / denom;
            m_im[k] = (mi * sr - mr * si) / denom;
        }
        fft_rad2(m_re, m_im, N_FFT, 1);

        /* Locate direct-sound arrival peak (locked near loopback latency if available) */
        int s_lo = 0;
        int s_hi = N_FFT / 2;
        if (ref_peak_idx > 0) {
            s_lo = ref_peak_idx - 480;
            if (s_lo < 0) s_lo = 0;
            s_hi = ref_peak_idx + 4800;
            if (s_hi > N_FFT / 2) s_hi = N_FFT / 2;
        }
        int peak_idx = s_lo;
        double peak_abs = 0.0;
        for (int n = s_lo; n < s_hi; n++) {
            double a = fabs(m_re[n]);
            if (a > peak_abs) {
                peak_abs = a;
                peak_idx = n;
            }
        }

        /* Window IR asymmetrically around peak (-5ms .. +140ms) */
        int w_start = peak_idx - pre_n;
        if (w_start < 0) w_start = 0;
        int w_end = peak_idx + post_n;
        if (w_end > N_FFT) w_end = N_FFT;

        for (int n = 0; n < N_FFT; n++) {
            double w = 0.0;
            if (n >= w_start && n < w_end) {
                if (n < peak_idx && pre_n > 0) {
                    double t = (double)(n - w_start) / (double)(peak_idx - w_start);
                    w = 0.5 * (1.0 - cos(PI * t));
                } else if (n > w_end - fade_post && fade_post > 0) {
                    double t = (double)(w_end - n) / (double)fade_post;
                    w = 0.5 * (1.0 - cos(PI * t));
                } else {
                    w = 1.0;
                }
            }
            m_re[n] *= w;
            m_im[n] = 0.0;
        }

        /* Re-FFT windowed IR and accumulate power spectrum */
        fft_rad2(m_re, m_im, N_FFT, 0);
        for (int k = 0; k <= N_FFT / 2; k++) {
            avg_pow[k] += m_re[k] * m_re[k] + m_im[k] * m_im[k];
        }
    }

    free(raw);
    free(s_re);
    free(s_im);
    free(s_pow);
    free(m_re);
    free(m_im);

    if (active_mics == 0) {
        if (diag) { fprintf(diag, "FAIL: active_mics=0\n"); fclose(diag); }
        free(avg_pow);
        printf("{\"ok\":false,\"error\":\"No mic signal detected (check mic mute switch and volume)\"}\n");
        return 1;
    }

    double avg_snr = snr_acc / (double)active_mics;
    if (avg_snr < 8.0) {
        if (diag) { fprintf(diag, "FAIL: avg_snr=%.1f\n", avg_snr); fclose(diag); }
        free(avg_pow);
        printf("{\"ok\":false,\"error\":\"Low mic SNR (%.1f dB) - check volume/mic mute\"}\n", avg_snr);
        return 1;
    }
    fprintf(stderr, "roomcal summary: active_mics=%d avg_snr=%.1f dB\n", active_mics, avg_snr);
    if (diag) { fprintf(diag, "OK: active_mics=%d avg_snr=%.1f dB\n", active_mics, avg_snr); fclose(diag); }

    for (int k = 0; k <= N_FFT / 2; k++) {
        avg_pow[k] /= (double)active_mics;
    }

    /* Evaluate fractional-octave smoothed magnitude on N_PLOT grid */
    Measurement m;
    memset(&m, 0, sizeof(m));
    m.has_measurement = 1;
    m.active_mics = active_mics;
    m.snr_db = avg_snr;
    m.timestamp = (long)time(NULL);
    init_log_grid(m.freqs, N_PLOT, 40.0, 15000.0);

    for (int i = 0; i < N_PLOT; i++) {
        double fc = m.freqs[i];
        double oct = (fc < 300.0) ? (1.0 / 6.0) : ((fc < 1200.0) ? (1.0 / 3.0) : 0.5);
        double f_lo = fc * pow(2.0, -oct * 0.5);
        double f_hi = fc * pow(2.0,  oct * 0.5);
        int k_lo = (int)floor(f_lo * (double)N_FFT / FS);
        int k_hi = (int)ceil(f_hi * (double)N_FFT / FS);
        if (k_lo < 1) k_lo = 1;
        if (k_hi > N_FFT / 2) k_hi = N_FFT / 2;
        if (k_hi < k_lo) k_hi = k_lo;

        double p_sum = 0.0;
        int cnt = 0;
        for (int k = k_lo; k <= k_hi; k++) {
            p_sum += avg_pow[k];
            cnt++;
        }
        double p_mean = (cnt > 0) ? (p_sum / (double)cnt) : 1e-18;
        if (p_mean < 1e-18) p_mean = 1e-18;
        m.measured_db[i] = 10.0 * log10(p_mean);
    }
    free(avg_pow);

    /* Normalize so median across 400..2500 Hz equals 0.0 dB */
    double ref_vals[N_PLOT];
    int ref_n = 0;
    for (int i = 0; i < N_PLOT; i++) {
        if (m.freqs[i] >= 400.0 && m.freqs[i] <= 2500.0) {
            ref_vals[ref_n++] = m.measured_db[i];
        }
    }
    double ref_db = 0.0;
    if (ref_n > 0) {
        qsort(ref_vals, (size_t)ref_n, sizeof(double), cmp_double);
        ref_db = ref_vals[ref_n / 2];
    }
    for (int i = 0; i < N_PLOT; i++) {
        m.measured_db[i] = clampd(m.measured_db[i] - ref_db, -24.0, 24.0);
    }

    save_measurement(&m);

    RoomState s;
    init_default_state(&s);
    s.enabled = 1;
    snprintf(s.mode, sizeof(s.mode), "%s", "calibrated");
    snprintf(s.target, sizeof(s.target), "%s", valid_target(target) ? target : "balanced");
    solve_peq_for_target(&m, s.target, s.filters);

    if (apply_filters_to_hardware(s.filters, 1, &s.headroom_db) != 0) {
        printf("{\"ok\":false,\"error\":\"Failed to write SY6045S hardware DSP\"}\n");
        return 1;
    }

    save_and_print_state(&s, &m);
    return 0;
}

/* ---------- Direct ALSA /dev/snd/pcmC0D1c 16-ch @ 48 kHz capture ---------- */
static void mask_set_bit(struct snd_mask *m, unsigned int bit) {
    m->bits[bit / 32] |= (1U << (bit % 32));
}

static void iv_set_single(struct snd_interval *iv, unsigned int val) {
    iv->min = val;
    iv->max = val;
    iv->openmin = 0;
    iv->openmax = 0;
    iv->integer = 1;
    iv->empty = 0;
}

static int open_pdm_capture(void) {
    int fd = -1;
    for (int tries = 0; tries < 10; tries++) {
        fd = open(PDM_DEV, O_RDWR | O_NONBLOCK);
        if (fd >= 0) break;
        if (errno == EBUSY || errno == EAGAIN) {
            usleep(50000);
            continue;
        }
        return -1;
    }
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
    memset(m_acc, 0, sizeof(*m_acc));
    mask_set_bit(m_acc, SNDRV_PCM_ACCESS_RW_INTERLEAVED);

    struct snd_mask *m_fmt = &hw.masks[SNDRV_PCM_HW_PARAM_FORMAT - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    memset(m_fmt, 0, sizeof(*m_fmt));
    mask_set_bit(m_fmt, SNDRV_PCM_FORMAT_S16_LE);

    struct snd_mask *m_sub = &hw.masks[SNDRV_PCM_HW_PARAM_SUBFORMAT - SNDRV_PCM_HW_PARAM_FIRST_MASK];
    memset(m_sub, 0, sizeof(*m_sub));
    mask_set_bit(m_sub, SNDRV_PCM_SUBFORMAT_STD);

    iv_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_CHANNELS - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], PDM_CHS);
    iv_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_RATE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], (unsigned int)FS);
    iv_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_PERIOD_SIZE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], PDM_PERIOD);
    iv_set_single(&hw.intervals[SNDRV_PCM_HW_PARAM_BUFFER_SIZE - SNDRV_PCM_HW_PARAM_FIRST_INTERVAL], PDM_BUF);

    hw.rmask = ~0U;
    if (ioctl(fd, SNDRV_PCM_IOCTL_HW_PARAMS, &hw) < 0) {
        fprintf(stderr, "PDM HW_PARAMS failed: %s\n", strerror(errno));
        close(fd);
        return -1;
    }

    struct snd_pcm_sw_params sw;
    memset(&sw, 0, sizeof(sw));
    sw.tstamp_mode = SNDRV_PCM_TSTAMP_NONE;
    sw.period_step = 1;
    sw.avail_min = PDM_PERIOD;
    sw.start_threshold = 1;
    sw.stop_threshold = PDM_BUF;
    sw.boundary = PDM_BUF;
    if (ioctl(fd, SNDRV_PCM_IOCTL_SW_PARAMS, &sw) < 0) {
        fprintf(stderr, "PDM SW_PARAMS failed: %s\n", strerror(errno));
        close(fd);
        return -1;
    }

    if (ioctl(fd, SNDRV_PCM_IOCTL_PREPARE) < 0 || ioctl(fd, SNDRV_PCM_IOCTL_START) < 0) {
        fprintf(stderr, "PDM PREPARE/START failed: %s\n", strerror(errno));
        close(fd);
        return -1;
    }
    return fd;
}

static int capture_and_analyze(const char *target) {
    int fd = open_pdm_capture();
    if (fd < 0) {
        printf("{\"ok\":false,\"error\":\"Cannot open ALSA PDM capture %s (%s)\"}\n", PDM_DEV, strerror(errno));
        return 1;
    }

    mkdir(CFG_DIR, 0755);
    FILE *out = fopen(LAST_CAP_PATH, "wb");
    if (!out) {
        close(fd);
        printf("{\"ok\":false,\"error\":\"Cannot create capture buffer file\"}\n");
        return 1;
    }

    int16_t *pcm_in = malloc(PDM_PERIOD * PDM_CHS * sizeof(int16_t));
    int16_t *pcm_out = malloc(PDM_PERIOD * IN_CHS * sizeof(int16_t));
    if (!pcm_in || !pcm_out) {
        free(pcm_in); free(pcm_out); fclose(out); close(fd);
        printf("{\"ok\":false,\"error\":\"Out of memory\"}\n");
        return 1;
    }

    double ch_sq[PDM_CHS];
    double dc_x[PDM_CHS];
    double dc_y[PDM_CHS];
    memset(ch_sq, 0, sizeof(ch_sq));
    memset(dc_x, 0, sizeof(dc_x));
    memset(dc_y, 0, sizeof(dc_y));
    long rms_frames = 0;
    long got_frames = 0;
    int timeouts = 0;

    while (got_frames < CAP_FRAMES) {
        struct pollfd pfd = { .fd = fd, .events = POLLIN };
        int pr = poll(&pfd, 1, 400);
        if (pr == 0) {
            if (++timeouts >= 6) break;
            continue;
        }
        if (pr < 0) {
            if (errno == EINTR) continue;
            break;
        }
        timeouts = 0;

        long want = CAP_FRAMES - got_frames;
        if (want > PDM_PERIOD) want = PDM_PERIOD;
        struct snd_xferi xf = { .result = 0, .buf = pcm_in, .frames = (snd_pcm_uframes_t)want };
        if (ioctl(fd, SNDRV_PCM_IOCTL_READI_FRAMES, &xf) < 0) {
            if (errno == EAGAIN) { usleep(5000); continue; }
            if (errno == EPIPE || errno == ESTRPIPE) {
                ioctl(fd, SNDRV_PCM_IOCTL_PREPARE);
                ioctl(fd, SNDRV_PCM_IOCTL_START);
                continue;
            }
            fprintf(stderr, "PDM read failed: %s\n", strerror(errno));
            break;
        }
        if (xf.result <= 0) continue;

        long nf = (long)xf.result;
        for (long f = 0; f < nf; f++) {
            const int16_t *src = &pcm_in[f * PDM_CHS];
            int16_t *dst = &pcm_out[f * IN_CHS];
            for (int m = 0; m < N_MICS; m++) dst[m] = src[m];
            dst[7] = src[8]; /* hardware loopback reference if present */
            if (got_frames + f >= 4800) {
                for (int c = 0; c < PDM_CHS; c++) {
                    double x = (double)src[c] / 32768.0;
                    double y = x - dc_x[c] + 0.9985 * dc_y[c];
                    dc_x[c] = x;
                    dc_y[c] = y;
                    ch_sq[c] += y * y;
                }
                rms_frames++;
            }
        }
        fwrite(pcm_out, sizeof(int16_t), (size_t)nf * IN_CHS, out);
        got_frames += nf;
    }

    free(pcm_in);
    free(pcm_out);
    fclose(out);
    close(fd);

    FILE *diag = fopen(DIAG_LOG_PATH, "w");
    if (diag) {
        fprintf(diag, "pdm captured %ld frames; RMS:", got_frames);
        if (rms_frames > 0) {
            for (int c = 0; c < PDM_CHS; c++) {
                fprintf(diag, " c%d=%.5f", c, sqrt(ch_sq[c] / (double)rms_frames));
            }
        }
        fprintf(diag, "\n");
        fclose(diag);
    }
    fprintf(stderr, "roomcal pdm captured %ld frames; RMS:", got_frames);
    if (rms_frames > 0) {
        for (int c = 0; c < PDM_CHS; c++) {
            fprintf(stderr, " c%d=%.4f", c, sqrt(ch_sq[c] / (double)rms_frames));
        }
    }
    fprintf(stderr, "\n");

    int rc = analyze_capture(LAST_CAP_PATH, target);
    unlink(LAST_CAP_PATH);
    return rc;
}

/* ---------- Main CLI ---------- */
int main(int argc, char **argv) {
    mkdir(CFG_DIR, 0755);

    if (argc < 2 || strcmp(argv[1], "--status") == 0) {
        RoomState s;
        Measurement m;
        load_state(&s);
        load_measurement(&m);
        char buf[8192];
        format_state_json(&s, &m, buf, sizeof(buf));
        fputs(buf, stdout);
        return 0;
    }

    if (strcmp(argv[1], "--verify-dsp") == 0) {
        PeqFilter test[N_BANDS];
        clear_filters(test);
        test[0] = (PeqFilter){ 120.0, -3.0, 1.5 };
        double hr = 0.0;
        if (apply_filters_to_hardware(test, 1, &hr) != 0) {
            fprintf(stderr, "verify-dsp write test failed: %s\n", strerror(errno));
            return 1;
        }
        usleep(100000);
        if (apply_filters_to_hardware(test, 0, &hr) != 0) {
            fprintf(stderr, "verify-dsp bypass failed: %s\n", strerror(errno));
            return 1;
        }
        printf("VERIFY_DSP_OK headroom=%.2f\n", hr);
        return 0;
    }

    if (strcmp(argv[1], "--bypass") == 0) {
        PeqFilter empty[N_BANDS];
        clear_filters(empty);
        double hr = 0.0;
        if (apply_filters_to_hardware(empty, 0, &hr) != 0) {
            printf("{\"ok\":false,\"error\":\"Bypass write failed\"}\n");
            return 1;
        }
        printf("{\"ok\":true,\"bypassed\":true}\n");
        return 0;
    }

    if (strcmp(argv[1], "--reset") == 0) {
        if (reset_hardware_defaults() != 0) {
            printf("{\"ok\":false,\"error\":\"Failed to reset SY6045S defaults\"}\n");
            return 1;
        }
        RoomState s;
        Measurement m;
        init_default_state(&s);
        load_measurement(&m);
        save_and_print_state(&s, &m);
        return 0;
    }

    if (strcmp(argv[1], "--apply-saved") == 0) {
        RoomState s;
        load_state(&s);
        if (s.enabled && strcmp(s.mode, "stock") != 0) {
            if (apply_filters_to_hardware(s.filters, 1, &s.headroom_db) != 0) {
                fprintf(stderr, "apply-saved failed: %s\n", strerror(errno));
                return 1;
            }
            fprintf(stderr, "roomcal applied saved mode=%s target=%s headroom=%.2f\n",
                    s.mode, s.target, s.headroom_db);
        } else {
            fprintf(stderr, "roomcal disabled/stock, leaving defaults\n");
        }
        return 0;
    }

    if (strcmp(argv[1], "--capture-analyze") == 0) {
        const char *target = "balanced";
        for (int i = 2; i + 1 < argc; i++) {
            if (strcmp(argv[i], "--target") == 0) target = argv[++i];
        }
        return capture_and_analyze(target);
    }

    if (strcmp(argv[1], "--analyze") == 0) {
        if (argc < 3) {
            printf("{\"ok\":false,\"error\":\"Missing capture path\"}\n");
            return 1;
        }
        const char *cap_path = argv[2];
        const char *target = "balanced";
        for (int i = 3; i + 1 < argc; i++) {
            if (strcmp(argv[i], "--target") == 0) target = argv[++i];
        }
        return analyze_capture(cap_path, target);
    }

    if (strcmp(argv[1], "--apply") == 0) {
        RoomState s;
        Measurement m;
        load_state(&s);
        load_measurement(&m);

        int mode_set = 0;
        int target_set = 0;
        for (int i = 2; i < argc; i++) {
            if (strcmp(argv[i], "--enabled") == 0 && i + 1 < argc) {
                s.enabled = atoi(argv[++i]) ? 1 : 0;
            } else if (strcmp(argv[i], "--mode") == 0 && i + 1 < argc) {
                const char *mv = argv[++i];
                if (valid_mode(mv)) {
                    snprintf(s.mode, sizeof(s.mode), "%s", mv);
                    mode_set = 1;
                }
            } else if (strcmp(argv[i], "--target") == 0 && i + 1 < argc) {
                const char *tv = argv[++i];
                if (valid_target(tv)) {
                    snprintf(s.target, sizeof(s.target), "%s", tv);
                    target_set = 1;
                }
            }
        }

        if (strcmp(s.mode, "stock") == 0 && mode_set) {
            clear_filters(s.filters);
            s.enabled = 0;
        } else if (strcmp(s.mode, "calibrated") == 0 && (mode_set || target_set)) {
            if (m.has_measurement) {
                solve_peq_for_target(&m, s.target, s.filters);
            } else {
                printf("{\"ok\":false,\"error\":\"No saved room measurement yet. Run calibration sweep first.\"}\n");
                return 1;
            }
        } else if (mode_set) {
            load_preset_filters(s.mode, s.filters);
        }

        if (apply_filters_to_hardware(s.filters, s.enabled, &s.headroom_db) != 0) {
            printf("{\"ok\":false,\"error\":\"Failed to write SY6045S hardware DSP\"}\n");
            return 1;
        }
        save_and_print_state(&s, &m);
        return 0;
    }

    printf("{\"ok\":false,\"error\":\"Unknown command\"}\n");
    return 1;
}
