#include <math.h>
#include "ledd_aquarium.h"
#include "ledd_chibi.h"
#include "ledd_config.h"
#include "ledd_flip_clock.h"
#include "ledd_render.h"

static float approach(float cur, float target, float up, float down) {
    if (cur < target) {
        cur += up;
        return (cur > target) ? target : cur;
    }
    if (cur > target) {
        cur -= down;
        return (cur < target) ? target : cur;
    }
    return cur;
}

void step_blends(BlendState *b, const RenderSnapshot *s) {
    int ch_active = (s->ch_state == CH_CONNECTING || s->ch_state == CH_LISTENING ||
                     s->ch_state == CH_SPEAKING);
    b->media = approach(b->media, s->active ? 1.0f : 0.0f, 0.10f, 0.10f);
    b->vol   = approach(b->vol,   s->vol_show ? 1.0f : 0.0f, 0.28f, 0.08f);
    b->mic   = approach(b->mic,   s->mic_show ? 1.0f : 0.0f, 0.28f, 0.10f);
    b->ch    = approach(b->ch,    ch_active ? 1.0f : 0.0f, 0.18f, 0.10f);
    b->bt    = approach(b->bt,    (s->bt_kind != BT_OV_NONE) ? 1.0f : 0.0f, 0.20f, 0.10f);
    b->cal     = approach(b->cal,     s->cal_show ? 1.0f : 0.0f, 0.25f, 0.12f);
    b->timer   = approach(b->timer,   s->timer_show ? 1.0f : 0.0f, 0.24f, 0.10f);
    b->weather = approach(b->weather, s->weather_show ? 1.0f : 0.0f, 0.16f, 0.10f);
    b->notify  = approach(b->notify,  (s->notify_show || s->canvas_show) ? 1.0f : 0.0f, 0.28f, 0.12f);
}

void compose_matrix(MatrixFrame out, const RenderSnapshot *s,
                    const BlendState *b, uint64_t t_ms) {
    MatrixFrame clk = {0}, vis = {0}, wm = {0}, nm = {0}, chm = {0}, btm = {0}, calm = {0}, timerm = {0}, micm = {0}, volm = {0};
    if (b->vol < 0.999f && b->mic < 0.999f) {
        if (b->timer < 0.999f && b->ch < 0.999f && b->bt < 0.999f && b->cal < 0.999f && b->notify < 0.999f) {
            if (b->media < 0.999f && b->weather < 0.999f) {
                if (s->clock_mode == CLOCK_AQUARIUM) render_aquarium_clock(clk, s->hh, s->mm, t_ms);
                else if (s->clock_mode == CLOCK_CHARLOTTE) render_flip_clock(clk, s->hh, s->mm, s->ss, t_ms);
                else render_clock(clk, s->hh, s->mm, t_ms);
            }
            if (b->media > 0.001f && b->weather < 0.999f) render_visualizer(vis, s->track, s->visualizer_mode, s->bands, s->peaks, t_ms);
            if (b->weather > 0.001f) render_weather_matrix(wm, s->weather_temp, s->weather_code, s->weather_is_day, t_ms);
        }
        if (b->notify > 0.001f && !s->timer_ringing) render_notify_or_canvas_matrix(nm, s, t_ms);
        if (b->ch > 0.001f && !s->timer_ringing) render_charlotte_matrix(chm, s->ch_state, s->bands, t_ms);
        if (b->bt > 0.001f && b->timer < 0.999f) render_bt_matrix(btm, s->bt_kind ? s->bt_kind : BT_OV_IDLE_PAIRING, t_ms);
        if (b->cal > 0.001f && b->timer < 0.999f) render_cal_matrix(calm, t_ms);
        if (b->timer > 0.001f) render_timer_matrix(timerm, s->timer_rem_sec, s->timer_total_sec,
                                                   s->timer_ringing, s->timer_kind, t_ms);
    }
    if (b->mic > 0.001f) render_mic_overlay(micm, s->mic_muted, t_ms);
    if (b->vol > 0.001f) render_volume_matrix(volm, s->vol_lvl, t_ms, s->vol_bounce,
                                              s->vol_dir, s->vol_seq, s->vol_delta);
    for (int y = 0; y < MATRIX_H; y++) {
        for (int x = 0; x < MATRIX_W; x++) {
            float v = (1.0f - b->media) * (float)clk[y][x] + b->media * (float)vis[y][x];
            v = (1.0f - b->weather) * v + b->weather * (float)wm[y][x];
            v = (1.0f - b->notify)  * v + b->notify  * (float)nm[y][x];
            v = (1.0f - b->ch)      * v + b->ch      * (float)chm[y][x];
            v = (1.0f - b->bt)      * v + b->bt      * (float)btm[y][x];
            v = (1.0f - b->cal)     * v + b->cal     * (float)calm[y][x];
            v = (1.0f - b->timer)   * v + b->timer   * (float)timerm[y][x];
            v = (1.0f - b->mic)     * v + b->mic     * (float)micm[y][x];
            v = (1.0f - b->vol)     * v + b->vol     * (float)volm[y][x];
            out[y][x] = (uint8_t)((v > 255.0f) ? 255.0f : v);
        }
    }
    if (s->timer_active && !s->timer_show && b->vol < 0.1f && b->mic < 0.1f) {
        float breath = 0.35f + 0.65f * fabsf(sinf((float)t_ms * 0.0025f));
        uint8_t dot = (uint8_t)(210.0f * breath);
        if (dot > out[0][24]) out[0][24] = dot;
    }
}

void compose_ring(RingFrame out, const RenderSnapshot *s,
                  const BlendState *b, float hue_phase, uint64_t t_ms) {
    RingFrame r_clk = {0}, r_vis = {0}, r_w = {0}, r_ch = {0}, r_bt = {0}, r_cal = {0}, r_timer = {0}, r_vol = {0};
    if (b->vol < 0.999f) {
        if (b->timer < 0.999f && b->ch < 0.999f && b->bt < 0.999f && b->cal < 0.999f) {
            if (b->media < 0.999f && b->weather < 0.999f) {
                if (s->clock_mode == CLOCK_AQUARIUM) render_ring_aquarium(r_clk, s->ss, t_ms);
                else if (s->clock_mode == CLOCK_CHARLOTTE) render_ring_flip_clock(r_clk, s->ss, t_ms);
                else render_ring_clock(r_clk, s->ss, t_ms);
            }
            if (b->media > 0.001f && b->weather < 0.999f) render_ring_visualizer(r_vis, s->bands, hue_phase);
            if (b->weather > 0.001f) render_ring_weather(r_w, s->weather_code, s->weather_is_day, t_ms);
        }
        if (b->ch > 0.001f && !s->timer_ringing) render_ring_charlotte(r_ch, s->ch_state, s->bands, t_ms);
        if (b->bt > 0.001f && b->timer < 0.999f) {
            if (s->bt_kind == BT_OV_CONNECTED || s->bt_kind == BT_OV_DISCONNECTED)
                render_ring_bt_banner(r_bt, s->bt_kind, t_ms);
            else render_ring_bt_pairing(r_bt, t_ms);
        }
        if (b->cal > 0.001f && b->timer < 0.999f) render_ring_cal(r_cal, t_ms);
        if (b->timer > 0.001f) render_ring_timer(r_timer, s->timer_rem_sec, s->timer_total_sec,
                                                 s->timer_ringing, t_ms);
    }
    if (b->vol > 0.001f) render_ring_volume(r_vol, s->vol_lvl, t_ms);

    for (int i = 0; i < RING_N; i++) {
        float rgb[3];
        for (int c = 0; c < 3; c++) {
            float v = (1.0f - b->media) * (float)r_clk[i][c] + b->media * (float)r_vis[i][c];
            v = (1.0f - b->weather) * v + b->weather * (float)r_w[i][c];
            v = (1.0f - b->ch)      * v + b->ch      * (float)r_ch[i][c];
            v = (1.0f - b->bt)      * v + b->bt      * (float)r_bt[i][c];
            v = (1.0f - b->cal)     * v + b->cal     * (float)r_cal[i][c];
            rgb[c] = (1.0f - b->timer) * v + b->timer * (float)r_timer[i][c];
        }
        if (s->mic_muted && !s->active && b->ch < 0.05f) {
            rgb[0] = 110.0f; rgb[1] = 6.0f; rgb[2] = 8.0f;
        } else if (s->mic_muted && (i < 3 || i >= RING_N - 3)) {
            rgb[0] = 140.0f; rgb[1] = 6.0f; rgb[2] = 8.0f;
        }
        for (int c = 0; c < 3; c++) {
            float v = (1.0f - b->vol) * rgb[c] + b->vol * (float)r_vol[i][c];
            out[i][c] = (uint8_t)fminf(255.0f, v);
        }
    }
    if (b->vol < 0.5f && (s->sunrise_pct > 0 || s->ring_flash_show)) {
        apply_ring_notify_and_sunrise(out, s, t_ms);
    }
}
