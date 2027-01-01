#ifndef LEDD_STATE_H
#define LEDD_STATE_H

#include <stdint.h>
#include "ledd_types.h"

extern LeddState g_state;

void state_init(void);
void state_record_vol_event(int new_lvl, int delta, int dir, uint64_t t_ms,
                            uint64_t overlay_ms, uint64_t apply_delay_ms);
void state_set_demo(DemoMode mode, uint64_t t_ms);
const char *charlotte_state_name(CharlotteState s);
const char *clock_mode_name(ClockMode m);
const char *visualizer_mode_name(VisualizerMode m);
void state_take_snapshot(uint64_t t_ms, int vol_chibi_busy, RenderSnapshot *out);

#endif /* LEDD_STATE_H */
