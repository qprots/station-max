#include <math.h>
#include "ledd_aquarium.h"
#include "ledd_config.h"

static uint32_t aq_rand(uint32_t *state) {
    uint32_t x = *state;
    if (x == 0) x = 0x51A7F00Du;
    x ^= x << 13;
    x ^= x >> 17;
    x ^= x << 5;
    *state = x;
    return x;
}

static float aq_randf(uint32_t *state, float lo, float hi) {
    float u = (float)(aq_rand(state) % 10000U) / 10000.0f;
    return lo + u * (hi - lo);
}

static void aq_spawn_bubble(AquariumState *st, int idx, float x, float y) {
    st->bubbles[idx].x = x;
    st->bubbles[idx].y = y;
    st->bubbles[idx].speed = aq_randf(&st->rng, 2.2f, 4.1f);
    st->bubbles[idx].wobble_phase = aq_randf(&st->rng, 0.0f, 2.0f * PI_F);
    st->bubbles[idx].active = 1;
}

static void aq_spawn_visitor(AquariumState *st) {
    AqVisitor *v = &st->visitor;
    v->kind = v->next_kind;
    v->next_kind = (v->kind == AQ_VIS_JELLY) ? AQ_VIS_TURTLE : AQ_VIS_JELLY;
    v->phase = aq_randf(&st->rng, 0.0f, 2.0f * PI_F);
    if (v->kind == AQ_VIS_JELLY) {
        v->dir = (aq_rand(&st->rng) & 1U) ? 1 : -1;
        v->x = (v->dir > 0) ? -3.0f : (float)(MATRIX_W + 1);
        v->y = aq_randf(&st->rng, 6.0f, 10.5f);
        v->speed = aq_randf(&st->rng, 1.3f, 2.0f);
    } else {
        v->dir = (aq_rand(&st->rng) & 1U) ? 1 : -1;
        v->x = (v->dir > 0) ? -5.0f : (float)(MATRIX_W + 1);
        v->y = aq_randf(&st->rng, 3.0f, 9.5f);
        v->speed = aq_randf(&st->rng, 2.0f, 3.0f);
    }
}

void aquarium_reset(AquariumState *st, uint64_t t_ms) {
    st->inited = 1;
    st->last_ms = t_ms;
    st->rng = (uint32_t)(t_ms ^ 0x2F6E2B1ULL);
    if (st->rng == 0) st->rng = 0xA9C4D31Bu;

    st->fish[0].x = 2.0f;
    st->fish[0].base_y = 4.5f;
    st->fish[0].amp_y = 1.2f;
    st->fish[0].speed = 3.2f;
    st->fish[0].bob_phase = 0.0f;
    st->fish[0].dir = 1;
    st->fish[0].plump = 1;

    st->fish[1].x = 19.0f;
    st->fish[1].base_y = 10.5f;
    st->fish[1].amp_y = 0.9f;
    st->fish[1].speed = 4.1f;
    st->fish[1].bob_phase = 2.1f;
    st->fish[1].dir = -1;
    st->fish[1].plump = 0;

    for (int i = 0; i < AQ_BUBBLE_COUNT; i++) {
        float bx = (i & 1) ? 21.0f : 3.0f;
        float by = 2.0f + (float)i * 2.8f;
        aq_spawn_bubble(st, i, bx, by);
    }

    st->crab.x = 11.0f;
    st->crab.dir = 1;
    st->crab.pause_s = 0.0f;
    st->crab.move_s = 2.0f;

    st->visitor.kind = AQ_VIS_JELLY;
    st->visitor.next_kind = AQ_VIS_TURTLE;
    st->visitor.x = 18.0f;
    st->visitor.y = 8.5f;
    st->visitor.speed = 1.6f;
    st->visitor.phase = 0.4f;
    st->visitor.dir = -1;
    st->visitor.cooldown_s = 0.0f;
}

static void step_fish(AquariumState *st, float dt) {
    for (int i = 0; i < AQ_FISH_COUNT; i++) {
        AqFish *f = &st->fish[i];
        f->x += (float)f->dir * f->speed * dt;
        f->bob_phase += dt * (1.8f + 0.4f * (float)i);

        int w = f->plump ? 5 : 4;
        if (f->dir > 0 && f->x > (float)(MATRIX_W + 2)) {
            f->dir = (aq_rand(&st->rng) % 3U == 0U) ? 1 : -1;
            f->x = (f->dir > 0) ? (float)(-w - 1) : (float)(MATRIX_W + 1);
            f->base_y = aq_randf(&st->rng, 2.5f, 11.0f);
            f->speed = f->plump ? aq_randf(&st->rng, 2.6f, 4.0f)
                                : aq_randf(&st->rng, 3.6f, 5.2f);
        } else if (f->dir < 0 && f->x < (float)(-w - 2)) {
            f->dir = (aq_rand(&st->rng) % 3U == 0U) ? -1 : 1;
            f->x = (f->dir > 0) ? (float)(-w - 1) : (float)(MATRIX_W + 1);
            f->base_y = aq_randf(&st->rng, 2.5f, 11.0f);
            f->speed = f->plump ? aq_randf(&st->rng, 2.6f, 4.0f)
                                : aq_randf(&st->rng, 3.6f, 5.2f);
        }

        if ((aq_rand(&st->rng) % 1000U) < 4U) {
            int bi = (int)(aq_rand(&st->rng) % AQ_BUBBLE_COUNT);
            if (!st->bubbles[bi].active) {
                float ny = f->base_y + f->amp_y * sinf(f->bob_phase);
                float nx = (f->dir > 0) ? (f->x + (float)w) : (f->x - 1.0f);
                aq_spawn_bubble(st, bi, nx, ny);
            }
        }
    }
}

static void step_crab(AquariumState *st, float dt) {
    AqCrab *c = &st->crab;
    if (c->pause_s > 0.0f) {
        c->pause_s -= dt;
        if (c->pause_s <= 0.0f) {
            c->move_s = aq_randf(&st->rng, 1.4f, 3.0f);
            if (aq_rand(&st->rng) & 1U) c->dir = -c->dir;
        }
        return;
    }
    c->x += (float)c->dir * 1.45f * dt;
    if (c->x < 2.0f)  { c->x = 2.0f;  c->dir = 1; }
    if (c->x > 18.0f) { c->x = 18.0f; c->dir = -1; }
    c->move_s -= dt;
    if (c->move_s <= 0.0f) {
        c->pause_s = aq_randf(&st->rng, 1.2f, 2.5f);
    }
}

static void step_visitor(AquariumState *st, float dt) {
    AqVisitor *v = &st->visitor;
    if (v->kind == AQ_VIS_NONE) {
        v->cooldown_s -= dt;
        if (v->cooldown_s <= 0.0f) aq_spawn_visitor(st);
        return;
    }
    v->phase += dt * ((v->kind == AQ_VIS_JELLY) ? 3.2f : 2.1f);
    float burst = (v->kind == AQ_VIS_JELLY)
        ? (0.45f + 0.85f * fmaxf(0.0f, sinf(v->phase)))
        : 1.0f;
    v->x += (float)v->dir * v->speed * burst * dt;
    if (v->kind == AQ_VIS_JELLY) {
        v->y -= 0.45f * sinf(v->phase) * dt;
        if (v->y < 2.0f) v->y = 2.0f;
        if (v->y > 10.5f) v->y = 10.5f;
    } else {
        v->y += 0.35f * sinf(v->phase) * dt;
    }
    if ((v->dir > 0 && v->x > (float)(MATRIX_W + 3)) ||
        (v->dir < 0 && v->x < -7.0f)) {
        v->kind = AQ_VIS_NONE;
        v->cooldown_s = aq_randf(&st->rng, 1.5f, 3.0f);
    }
}

void aquarium_step(AquariumState *st, uint64_t t_ms) {
    if (!st->inited || t_ms < st->last_ms || (t_ms - st->last_ms) > 1000ULL) {
        aquarium_reset(st, t_ms);
        return;
    }
    float dt = (float)(t_ms - st->last_ms) / 1000.0f;
    if (dt < 0.0f) dt = 0.0f;
    if (dt > 0.1f) dt = 0.1f;
    st->last_ms = t_ms;

    step_fish(st, dt);
    step_crab(st, dt);
    step_visitor(st, dt);

    for (int i = 0; i < AQ_BUBBLE_COUNT; i++) {
        AqBubble *b = &st->bubbles[i];
        if (!b->active) {
            float bx = (aq_rand(&st->rng) & 1U) ? 21.0f : 3.0f;
            aq_spawn_bubble(st, i, bx + aq_randf(&st->rng, -1.0f, 1.0f), 13.5f);
            continue;
        }
        b->y -= b->speed * dt;
        b->wobble_phase += dt * 3.5f;
        if (b->y < 0.5f) {
            b->active = 0;
        }
    }
}
