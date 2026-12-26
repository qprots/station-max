#ifndef LEDD_RENDER_H
#define LEDD_RENDER_H

#include <stdint.h>
#include "ledd_types.h"

void hsv_to_rgb(float h, float s, float v, uint8_t *r, uint8_t *g, uint8_t *b);
void render_ring_clock(RingFrame rgb, int ss, uint64_t t_ms);
void render_ring_visualizer(RingFrame rgb, const float bands[MATRIX_W], float hue_phase);
void render_ring_volume(RingFrame rgb, int level, uint64_t t_ms);
void render_ring_bt_pairing(RingFrame rgb, uint64_t t_ms);
void render_ring_bt_banner(RingFrame rgb, BtOverlayKind kind, uint64_t t_ms);
void render_ring_cal(RingFrame rgb, uint64_t t_ms);
void render_ring_charlotte(RingFrame rgb, CharlotteState ch_state,
                           const float bands[MATRIX_W], uint64_t t_ms);

void render_clock(MatrixFrame frame, int hh, int mm, uint64_t t_ms);
void render_visualizer(MatrixFrame frame, const char *track, VisualizerMode mode,
                       const float bands[MATRIX_W], const float peaks[MATRIX_W], uint64_t t_ms);
void render_bt_matrix(MatrixFrame frame, BtOverlayKind kind, uint64_t t_ms);
void render_cal_matrix(MatrixFrame frame, uint64_t t_ms);
void render_mic_overlay(MatrixFrame frame, int muted, uint64_t t_ms);
void render_timer_matrix(MatrixFrame frame, int rem_sec, int total_sec,
                         int ringing, int kind, uint64_t t_ms);
void render_ring_timer(RingFrame rgb, int rem_sec, int total_sec,
                       int ringing, uint64_t t_ms);
void apply_timer_controls(const char *body, uint64_t t_ms);
void render_weather_matrix(MatrixFrame frame, int temp, int wmo_code,
                           int is_day, uint64_t t_ms);
void render_ring_weather(RingFrame rgb, int wmo_code, int is_day, uint64_t t_ms);
int apply_weather_and_night_controls(const char *body, uint64_t t_ms);
void handle_tv_control(const char *action);
void apply_notify_and_canvas_controls(const char *body, uint64_t t_ms);
void render_notify_or_canvas_matrix(MatrixFrame frame, const RenderSnapshot *s, uint64_t t_ms);
void apply_ring_notify_and_sunrise(RingFrame rgb, const RenderSnapshot *s, uint64_t t_ms);

void apply_live_overrides(RenderSnapshot *s, uint64_t t_ms);
void step_blends(BlendState *b, const RenderSnapshot *s);
void update_demo_snapshot(const CliOptions *opt, uint64_t t_ms, uint64_t start_ms,
                          uint32_t *demo_seq, int *last_lvl, uint64_t *last_bounce,
                          RenderSnapshot *s);
void compose_matrix(MatrixFrame out, const RenderSnapshot *s,
                    const BlendState *b, uint64_t t_ms);
void compose_ring(RingFrame out, const RenderSnapshot *s,
                  const BlendState *b, float hue_phase, uint64_t t_ms);

void run_chibi_preview(void);
void run_vol_preview(void);
void run_vis_preview(void);
void run_weather_preview(void);

#endif /* LEDD_RENDER_H */
