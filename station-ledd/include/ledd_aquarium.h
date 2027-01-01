#ifndef LEDD_AQUARIUM_H
#define LEDD_AQUARIUM_H

#include <stdint.h>
#include "ledd_types.h"

#define AQ_FISH_COUNT 2
#define AQ_BUBBLE_COUNT 5

typedef struct {
    float x;
    float base_y;
    float amp_y;
    float speed;
    float bob_phase;
    int dir;      /* +1 right, -1 left */
    int plump;    /* 1 = goldfish, 0 = minnow */
} AqFish;

typedef struct {
    float x;
    float y;
    float speed;
    float wobble_phase;
    int active;
} AqBubble;

typedef struct {
    float x;
    int dir;
    float pause_s;
    float move_s;
} AqCrab;

typedef enum {
    AQ_VIS_NONE = 0,
    AQ_VIS_JELLY = 1,
    AQ_VIS_TURTLE = 2
} AqVisitorKind;

typedef struct {
    AqVisitorKind kind;
    AqVisitorKind next_kind;
    float x;
    float y;
    float speed;
    float phase;
    int dir;
    float cooldown_s;
} AqVisitor;

typedef struct {
    int inited;
    uint64_t last_ms;
    uint32_t rng;
    AqFish fish[AQ_FISH_COUNT];
    AqBubble bubbles[AQ_BUBBLE_COUNT];
    AqCrab crab;
    AqVisitor visitor;
} AquariumState;

void aquarium_reset(AquariumState *st, uint64_t t_ms);
void aquarium_step(AquariumState *st, uint64_t t_ms);
void aquarium_render_scene(MatrixFrame frame, const AquariumState *st,
                           int hh, int mm, uint64_t t_ms);
void render_aquarium_clock(MatrixFrame frame, int hh, int mm, uint64_t t_ms);
void render_ring_aquarium(RingFrame rgb, int ss, uint64_t t_ms);
void run_aquarium_preview(void);

#endif /* LEDD_AQUARIUM_H */
