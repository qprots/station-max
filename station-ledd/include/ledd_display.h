#ifndef LEDD_DISPLAY_H
#define LEDD_DISPLAY_H

#include <linux/fb.h>
#include <stddef.h>
#include <stdint.h>
#include "ledd_types.h"

typedef struct {
    int fb_fd;
    struct fb_var_screeninfo vinfo;
    struct fb_fix_screeninfo finfo;
    uint8_t *fb_mem;
    size_t fb_size;

    int ring_fd;
    struct fb_var_screeninfo vinfo5;
    struct fb_fix_screeninfo finfo5;
    uint8_t *ring_mem;
    size_t ring_size;
    int r_off;
    int g_off;
    int b_off;
} FbDevices;

void attach_ring_triggers(void);
void init_light_sensor(void);
void apply_brightness(int log_init);

int fb_open_all(FbDevices *dev);
void fb_present_matrix(FbDevices *dev, const MatrixFrame frame);
void fb_present_ring(FbDevices *dev, const RingFrame ring);
void fb_close_all(FbDevices *dev);

#endif /* LEDD_DISPLAY_H */
