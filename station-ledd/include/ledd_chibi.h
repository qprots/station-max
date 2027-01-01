#ifndef LEDD_CHIBI_H
#define LEDD_CHIBI_H

#include <stdint.h>
#include "ledd_types.h"

uint32_t chibi_rand(uint32_t *state);
void put_chibi_px(MatrixFrame frame, int cx, int top_y, int lx, int ly, int flip, uint8_t v);
void draw_chibi_shadow(MatrixFrame frame, int cx, int dy);

void draw_emote_heart(MatrixFrame frame, int x0, int y0, float intensity);
void draw_emote_sparkle(MatrixFrame frame, int cx, int cy, int phase, float intensity);
void draw_emote_note(MatrixFrame frame, int x0, int y0, float intensity);
void draw_emote_think(MatrixFrame frame, int bx, int dir, uint64_t t_ms);

void draw_chibi_front(MatrixFrame frame, const ChibiPoseParams *p);
void draw_chibi_walk(MatrixFrame frame, int cx, int top_y, int flip,
                     ChibiEye eye_mode, int mouth_mode, int tail_lift, int walk_step);
void draw_chibi_back(MatrixFrame frame, int cx, int top_y, int tail_lift);
void chibi_fill_pose(ChibiPoseParams *p, const ChibiState *st,
                     CharlotteState ch_state, float voice_e, uint64_t el, uint64_t t_ms);
void render_chibi_pose(MatrixFrame frame, const ChibiPoseParams *p);
void render_charlotte_matrix(MatrixFrame frame, CharlotteState ch_state,
                             const float bands[MATRIX_W], uint64_t t_ms);

void draw_vol_knob_and_hud(MatrixFrame frame, int level, float knob_angle_deg,
                           int bounce_dy, int spinning_fast, uint64_t t_ms);
void draw_chibi_turn_knob(MatrixFrame frame, int cx, int top_y, int hand_y,
                          ChibiEye eye_mode, int mouth_mode, int sweat,
                          int tail_lift, uint64_t t_ms);
void draw_chibi_slip(MatrixFrame frame, int cx, uint64_t t_ms);
void draw_chibi_flop(MatrixFrame frame, uint64_t t_ms, uint64_t flop_el_ms);
int vol_chibi_is_busy(void);
void render_volume_matrix(MatrixFrame frame, int level, uint64_t t_ms,
                          uint64_t bounce_ms, int vol_dir, uint32_t ev_seq, int ev_delta);

#endif /* LEDD_CHIBI_H */
