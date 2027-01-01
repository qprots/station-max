#ifndef LEDD_INPUT_H
#define LEDD_INPUT_H

#include <stddef.h>
#include "ledd_types.h"

void *wheel_thread(void *arg);
void *alice_state_thread(void *arg);
void *remote_thread(void *arg);
void *buttons_thread(void *arg);
void *btn_action_thread(void *arg);
void *vol_thread(void *arg);

int get_android_volume(void);
int set_android_volume(int vol);

int http_charlotte(const char *method, const char *path, char *resp, size_t resp_sz);
CharlotteState parse_charlotte_state(const char *resp);
void apply_mic_mute(int muted);
void trigger_charlotte_button(void);
void autostart_charlotte_service(void);

#endif /* LEDD_INPUT_H */
