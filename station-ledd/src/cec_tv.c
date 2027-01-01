#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include "ledd_render.h"
#include "ledd_util.h"

#define CEC_CMD_PATH "/sys/class/cec/cmd"
#define CEC_PHYS_PATH "/sys/class/cec/physical_addr"

static int send_cec_hex(const char *frame) {
    int fd = open(CEC_CMD_PATH, O_WRONLY);
    if (fd < 0) {
        log_msg("cec open %s failed", CEC_CMD_PATH);
        return -1;
    }
    char buf[64];
    int len = snprintf(buf, sizeof(buf), "%s\n", frame);
    ssize_t w = write(fd, buf, (size_t)len);
    close(fd);
    log_msg("cec tx '%s' -> %zd", frame, w);
    return (w > 0) ? 0 : -1;
}

static void read_phys_addr(char *hi, char *lo) {
    hi[0] = '1'; hi[1] = '0'; hi[2] = '\0';
    lo[0] = '0'; lo[1] = '0'; lo[2] = '\0';
    FILE *f = fopen(CEC_PHYS_PATH, "r");
    if (!f) return;
    char raw[16] = "";
    if (fscanf(f, "%15s", raw) == 1 && strlen(raw) >= 4) {
        hi[0] = raw[0]; hi[1] = raw[1];
        lo[0] = raw[2]; lo[1] = raw[3];
    }
    fclose(f);
}

void handle_tv_control(const char *action) {
    if (!action || !action[0]) return;
    if (strcmp(action, "power_on") == 0 || strcmp(action, "on") == 0 || strcmp(action, "wake") == 0) {
        send_cec_hex("40 04");
        usleep(120000);
        char hi[4], lo[4], frame[32];
        read_phys_addr(hi, lo);
        snprintf(frame, sizeof(frame), "4F 82 %s %s", hi, lo);
        send_cec_hex(frame);
        inject_key_uinput(143); /* KEY_WAKEUP */
    } else if (strcmp(action, "power_off") == 0 || strcmp(action, "off") == 0 || strcmp(action, "standby") == 0) {
        send_cec_hex("40 36");
    } else if (strcmp(action, "home") == 0) {
        inject_key_uinput(102); /* KEY_HOME */
    } else if (strcmp(action, "back") == 0) {
        inject_key_uinput(158); /* KEY_BACK */
    } else if (strcmp(action, "select") == 0 || strcmp(action, "ok") == 0) {
        inject_key_uinput(353); /* KEY_SELECT */
    } else if (strcmp(action, "up") == 0) {
        inject_key_uinput(103); /* KEY_UP */
    } else if (strcmp(action, "down") == 0) {
        inject_key_uinput(108); /* KEY_DOWN */
    } else if (strcmp(action, "left") == 0) {
        inject_key_uinput(105); /* KEY_LEFT */
    } else if (strcmp(action, "right") == 0) {
        inject_key_uinput(106); /* KEY_RIGHT */
    } else {
        log_msg("tv unknown action: %s", action);
    }
}
