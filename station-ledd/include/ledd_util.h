#ifndef LEDD_UTIL_H
#define LEDD_UTIL_H

#include <signal.h>
#include <stddef.h>
#include <stdint.h>

extern volatile sig_atomic_t g_running;

void log_open(int append);
void log_close(void);
void log_msg(const char *fmt, ...);
void on_sig(int sig);

uint64_t now_ms(void);
float clampf(float v, float lo, float hi);
void get_local_hhmmss(int utc_offset_sec, int *hh, int *mm, int *ss);

int run_argv_as_shell(const char *const argv[], char *out, size_t out_sz, int set_shell_ctx);
int run_cmd_as_shell(const char *cmd, const char *arg1, const char *arg2,
                     char *out, size_t out_sz, int set_shell_ctx);
int inject_key_uinput(int linux_key);

int write_cfg_int(const char *path, int val);
int read_manual_cfg(const char *path, int min_v, int max_v, int *out_v);

#endif /* LEDD_UTIL_H */
