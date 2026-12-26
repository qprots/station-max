#ifndef RES_AQUARIUM_H
#define RES_AQUARIUM_H

#include <stdint.h>
#include "ledd_config.h"

#define AQ_KELP_COUNT 3

typedef struct {
    int x;
    int height;
    float phase;
} AqKelpDef;

static const AqKelpDef AQ_KELP[AQ_KELP_COUNT] = {
    {  1, 6, 0.0f },
    {  6, 4, 1.9f },
    { 23, 7, 3.6f }
};

/* Seabed top Y row across the 25-column matrix */
static const uint8_t AQ_SEABED_Y[MATRIX_W] = {
    14, 14, 15, 15, 15, 15, 15, 15, 15, 15,
    14, 14, 14, 15, 15, 15, 15, 15, 15, 15,
    15, 15, 14, 14, 14
};

/*
 * Sprite palette codes:
 *   0 = transparent
 *   1 = fin / soft (135)
 *   2 = body       (185)
 *   3 = eye        (75, direct write for crisp contrast)
 *   4 = accent     (210)
 */

/* Plump goldfish (5x3, facing right), 2 tail-wag frames */
static const uint8_t AQ_FISH_PLUMP[2][3][5] = {
    {
        { 1, 0, 2, 2, 0 },
        { 1, 2, 2, 3, 4 },
        { 0, 0, 1, 2, 0 }
    },
    {
        { 0, 0, 2, 2, 0 },
        { 1, 2, 2, 3, 4 },
        { 1, 0, 1, 2, 0 }
    }
};

/* Sleek minnow (4x3, facing right), 2 tail-wag frames */
static const uint8_t AQ_FISH_MINNOW[2][3][4] = {
    {
        { 1, 0, 0, 0 },
        { 1, 2, 2, 3 },
        { 0, 0, 1, 0 }
    },
    {
        { 0, 0, 0, 0 },
        { 1, 2, 2, 3 },
        { 1, 0, 1, 0 }
    }
};

/* Seabed crab (5x3), 2 claw-snip / scuttle frames */
static const uint8_t AQ_CRAB[2][3][5] = {
    {
        { 4, 0, 0, 0, 4 },
        { 0, 2, 3, 2, 0 },
        { 1, 0, 1, 0, 1 }
    },
    {
        { 0, 4, 0, 4, 0 },
        { 0, 2, 3, 2, 0 },
        { 0, 1, 0, 1, 0 }
    }
};

/* Jellyfish (3x4), 2 bell-pulse frames */
static const uint8_t AQ_JELLY[2][4][3] = {
    {
        { 0, 4, 0 },
        { 4, 2, 4 },
        { 1, 0, 1 },
        { 0, 1, 0 }
    },
    {
        { 0, 4, 0 },
        { 2, 4, 2 },
        { 0, 1, 0 },
        { 1, 0, 1 }
    }
};

/* Sea turtle (5x3, facing right), 2 flipper-glide frames */
static const uint8_t AQ_TURTLE[2][3][5] = {
    {
        { 0, 1, 4, 1, 0 },
        { 1, 2, 4, 2, 3 },
        { 0, 1, 2, 1, 0 }
    },
    {
        { 0, 0, 4, 0, 0 },
        { 1, 2, 4, 2, 3 },
        { 1, 0, 2, 0, 1 }
    }
};

#endif /* RES_AQUARIUM_H */
