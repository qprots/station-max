#include <math.h>
#include "ledd_audio.h"
#include "ledd_config.h"

static float g_hann[FFT_N];
static int g_fft_inited = 0;

void init_fft(void) {
    if (g_fft_inited) return;
    for (int i = 0; i < FFT_N; i++) {
        g_hann[i] = 0.5f * (1.0f - cosf(2.0f * PI_F * (float)i / (float)(FFT_N - 1)));
    }
    g_fft_inited = 1;
}

const float *fft_hann_window(void) {
    init_fft();
    return g_hann;
}

void fft_512(float *re, float *im) {
    int j = 0;
    for (int i = 0; i < FFT_N; i++) {
        if (i < j) {
            float tr = re[i], ti = im[i];
            re[i] = re[j];
            im[i] = im[j];
            re[j] = tr;
            im[j] = ti;
        }
        int m = FFT_N >> 1;
        while (m >= 1 && j >= m) {
            j -= m;
            m >>= 1;
        }
        j += m;
    }
    for (int s = 1; s <= 9; s++) {
        int m = 1 << s;
        int half = m >> 1;
        float theta = -2.0f * PI_F / (float)m;
        float wpr = cosf(theta), wpi = sinf(theta);
        for (int k = 0; k < FFT_N; k += m) {
            float wr = 1.0f, wi = 0.0f;
            for (int n = 0; n < half; n++) {
                int i1 = k + n;
                int i2 = i1 + half;
                float tr = wr * re[i2] - wi * im[i2];
                float ti = wr * im[i2] + wi * re[i2];
                re[i2] = re[i1] - tr;
                im[i2] = im[i1] - ti;
                re[i1] += tr;
                im[i1] += ti;
                float nwr = wr * wpr - wi * wpi;
                wi = wr * wpi + wi * wpr;
                wr = nwr;
            }
        }
    }
}
