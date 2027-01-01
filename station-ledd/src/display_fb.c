#include <errno.h>
#include <fcntl.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_display.h"
#include "ledd_util.h"

static int open_ring_fb(FbDevices *dev) {
    attach_ring_triggers();
    dev->ring_fd = open(FB_RING_DEV, O_RDWR);
    dev->ring_mem = MAP_FAILED;
    dev->ring_size = 0;
    dev->r_off = 0;
    dev->g_off = 1;
    dev->b_off = 2;

    if (dev->ring_fd < 0) {
        log_msg("fb5 open skipped (%s): %s", FB_RING_DEV, strerror(errno));
        return 0;
    }
    if (ioctl(dev->ring_fd, FBIOGET_VSCREENINFO, &dev->vinfo5) != 0 ||
        ioctl(dev->ring_fd, FBIOGET_FSCREENINFO, &dev->finfo5) != 0) {
        log_msg("fb5 ioctl failed: %s", strerror(errno));
        close(dev->ring_fd);
        dev->ring_fd = -1;
        return 0;
    }
    dev->ring_size = dev->finfo5.smem_len
        ? dev->finfo5.smem_len
        : (size_t)dev->finfo5.line_length * dev->vinfo5.yres_virtual;
    dev->ring_mem = mmap(NULL, dev->ring_size, PROT_READ | PROT_WRITE, MAP_SHARED, dev->ring_fd, 0);
    if (dev->ring_mem == MAP_FAILED) {
        log_msg("fb5 mmap failed: %s", strerror(errno));
        close(dev->ring_fd);
        dev->ring_fd = -1;
        return 0;
    }
    if (dev->vinfo5.red.length && dev->vinfo5.green.length && dev->vinfo5.blue.length) {
        dev->r_off = (int)(dev->vinfo5.red.offset / 8);
        dev->g_off = (int)(dev->vinfo5.green.offset / 8);
        dev->b_off = (int)(dev->vinfo5.blue.offset / 8);
    }
    log_msg("FB %s ready: %ux%u %ubpp stride=%u rgb_off=(%d,%d,%d)",
            FB_RING_DEV, dev->vinfo5.xres, dev->vinfo5.yres, dev->vinfo5.bits_per_pixel,
            dev->finfo5.line_length, dev->r_off, dev->g_off, dev->b_off);
    return 0;
}

int fb_open_all(FbDevices *dev) {
    memset(dev, 0, sizeof(*dev));
    dev->fb_fd = open(FB_DEV, O_RDWR);
    dev->ring_fd = -1;
    dev->fb_mem = MAP_FAILED;
    dev->ring_mem = MAP_FAILED;
    if (dev->fb_fd < 0) {
        log_msg("failed to open %s: %s", FB_DEV, strerror(errno));
        return -1;
    }
    if (ioctl(dev->fb_fd, FBIOGET_VSCREENINFO, &dev->vinfo) < 0 ||
        ioctl(dev->fb_fd, FBIOGET_FSCREENINFO, &dev->finfo) < 0) {
        log_msg("fb ioctl failed: %s", strerror(errno));
        close(dev->fb_fd);
        dev->fb_fd = -1;
        return -1;
    }
    dev->fb_size = dev->finfo.smem_len
        ? dev->finfo.smem_len
        : (size_t)dev->finfo.line_length * dev->vinfo.yres_virtual;
    dev->fb_mem = mmap(NULL, dev->fb_size, PROT_READ | PROT_WRITE, MAP_SHARED, dev->fb_fd, 0);
    if (dev->fb_mem == MAP_FAILED) {
        log_msg("fb mmap failed: %s", strerror(errno));
        close(dev->fb_fd);
        dev->fb_fd = -1;
        return -1;
    }
    log_msg("FB %s ready: %ux%u %ubpp stride=%u", FB_DEV, dev->vinfo.xres, dev->vinfo.yres,
            dev->vinfo.bits_per_pixel, dev->finfo.line_length);
    return open_ring_fb(dev);
}

void fb_present_matrix(FbDevices *dev, const MatrixFrame frame) {
    int bpp = (int)(dev->vinfo.bits_per_pixel / 8);
    if (bpp < 3) bpp = 3;
    for (int y = 0; y < MATRIX_H; y++) {
        uint8_t *row = dev->fb_mem + (size_t)y * dev->finfo.line_length;
        for (int x = 0; x < MATRIX_W; x++) {
            uint8_t v = frame[y][x];
            row[x * bpp + 0] = v;
            row[x * bpp + 1] = v;
            row[x * bpp + 2] = v;
        }
    }
    dev->vinfo.yoffset = 0;
    dev->vinfo.activate = FB_ACTIVATE_VBL;
    ioctl(dev->fb_fd, FBIOPAN_DISPLAY, &dev->vinfo);
}

void fb_present_ring(FbDevices *dev, const RingFrame ring) {
    if (dev->ring_fd < 0 || dev->ring_mem == MAP_FAILED) return;
    int bpp5 = (int)(dev->vinfo5.bits_per_pixel / 8);
    if (bpp5 < 3) bpp5 = 3;
    for (int i = 0; i < RING_N; i++) {
        dev->ring_mem[i * bpp5 + dev->r_off] = ring[i][0];
        dev->ring_mem[i * bpp5 + dev->g_off] = ring[i][1];
        dev->ring_mem[i * bpp5 + dev->b_off] = ring[i][2];
    }
    dev->vinfo5.yoffset = 0;
    dev->vinfo5.activate = FB_ACTIVATE_VBL;
    ioctl(dev->ring_fd, FBIOPAN_DISPLAY, &dev->vinfo5);
}

void fb_close_all(FbDevices *dev) {
    if (dev->fb_fd >= 0 && dev->fb_mem != MAP_FAILED) {
        memset(dev->fb_mem, 0, dev->fb_size);
        ioctl(dev->fb_fd, FBIOPAN_DISPLAY, &dev->vinfo);
        munmap(dev->fb_mem, dev->fb_size);
        close(dev->fb_fd);
    }
    if (dev->ring_fd >= 0 && dev->ring_mem != MAP_FAILED) {
        memset(dev->ring_mem, 0, dev->ring_size);
        ioctl(dev->ring_fd, FBIOPAN_DISPLAY, &dev->vinfo5);
        munmap(dev->ring_mem, dev->ring_size);
        close(dev->ring_fd);
    }
}
