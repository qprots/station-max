#include <math.h>
#include "ledd_chibi.h"
#include "ledd_util.h"

void chibi_fill_pose(ChibiPoseParams *p, const ChibiState *st,
                     CharlotteState ch_state, float voice_e, uint64_t el, uint64_t t_ms) {
    uint64_t bt = t_ms % 3900ULL;
    int blinking = (bt < 150ULL) || (((t_ms / 3900ULL) % 3ULL == 2ULL) && bt >= 260ULL && bt < 400ULL);
    int mouth = 0;
    if (ch_state == CH_SPEAKING) mouth = (voice_e > 0.34f) ? 3 : ((voice_e > 0.15f) ? 2 : 1);
    else if (st->action == ACT_WAVE || st->action == ACT_HEART ||
             st->action == ACT_DANCE || st->action == ACT_WINK ||
             (ch_state == CH_LISTENING && voice_e > 0.25f)) mouth = 1;

    p->cx = (int)lroundf(clampf(st->x, 5.0f, 19.0f));
    p->dy = 0;
    p->pose = CHIBI_POSE_FRONT;
    p->flip = st->facing;
    p->action = st->action;
    p->eye = blinking ? EYE_BLINK : EYE_OPEN;
    p->gaze_y = 0;
    p->mouth = mouth;
    p->blush = 0;
    p->tail_lift = 0;
    p->walk_step = ((int)floorf(st->walk_phase)) & 3;
    p->dance_beat = (int)((el / 280ULL) % 4ULL);
    p->wave_frame = (int)((el / 180ULL) & 1ULL);
    p->t_ms = t_ms;
    p->prog = (st->action_dur_ms > 0)
            ? clampf((float)el / (float)st->action_dur_ms, 0.0f, 1.0f) : 0.0f;

    if (ch_state == CH_CONNECTING) {
        if ((el % 3400ULL) < 1800ULL) {
            p->pose = CHIBI_POSE_WALK;
            p->dy = (p->walk_step == 1 || p->walk_step == 3) ? -1 : 0;
            p->tail_lift = (p->dy < 0);
        } else {
            p->gaze_y = -1;
        }
    } else if (st->action == ACT_WALK) {
        p->pose = CHIBI_POSE_WALK;
        p->dy = (p->walk_step == 1 || p->walk_step == 3) ? -1 : 0;
        p->tail_lift = (p->dy < 0);
    } else if (st->action == ACT_WAVE) {
        p->eye = blinking ? EYE_BLINK : EYE_HAPPY;
        p->blush = 1;
        p->tail_lift = p->wave_frame;
    } else if (st->action == ACT_HEART) {
        p->eye = EYE_HAPPY;
        p->blush = 1;
        if (p->prog > 0.25f && p->prog < 0.55f) p->dy = -2;
        else if (p->prog > 0.15f && p->prog < 0.65f) p->dy = -1;
        p->tail_lift = (p->dy < 0);
    } else if (st->action == ACT_DANCE) {
        p->eye = EYE_HAPPY;
        p->blush = 1;
        p->dy = (p->dance_beat & 1) ? -1 : 0;
        p->tail_lift = (p->dance_beat & 1);
    } else if (st->action == ACT_TWIRL) {
        if (el < 220ULL)       { p->eye = EYE_HAPPY; }
        else if (el < 440ULL)  { p->pose = CHIBI_POSE_WALK; p->flip = 0; p->walk_step = 1; p->dy = -1; p->tail_lift = 1; }
        else if (el < 840ULL)  { p->pose = CHIBI_POSE_BACK; p->dy = -1; p->tail_lift = 1; }
        else if (el < 1080ULL) { p->pose = CHIBI_POSE_WALK; p->flip = 1; p->walk_step = 3; p->dy = -1; p->tail_lift = 1; }
        else                   { p->eye = EYE_WINK; p->blush = 1; }
    } else if (st->action == ACT_WINK) {
        p->eye = EYE_WINK;
        p->blush = 1;
    } else if (ch_state == CH_LISTENING && voice_e > 0.28f) {
        p->dy = -1;
        p->tail_lift = 1;
    }
}
