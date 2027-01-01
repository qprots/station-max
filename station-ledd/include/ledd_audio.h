#ifndef LEDD_AUDIO_H
#define LEDD_AUDIO_H

void init_fft(void);
const float *fft_hann_window(void);
void fft_512(float *re, float *im);
void *audio_thread(void *arg);

#endif /* LEDD_AUDIO_H */
