#ifndef LEDD_ALARM_H
#define LEDD_ALARM_H

#include <stdint.h>

/* Poll the stock Yandex io.sdk alarms.dat file and mirror an active
 * countdown timer / ringing timer into g_state for the LED renderer. */
void poll_alice_alarms(uint64_t t_ms);

#endif /* LEDD_ALARM_H */
