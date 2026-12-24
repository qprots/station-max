#ifndef RES_KNOB_H
#define RES_KNOB_H

#define KNOB_CX 16
#define KNOB_CY 9
#define KNOB_RIM_COUNT 12

static const int KNOB_RIM_OFFSETS[KNOB_RIM_COUNT][2] = {
    { -1, -2 }, { 0, -2 }, { 1, -2 },
    { -2, -1 }, { 2, -1 },
    { -2,  0 }, { 2,  0 },
    { -2,  1 }, { 2,  1 },
    { -1,  2 }, { 0,  2 }, { 1,  2 }
};

#endif /* RES_KNOB_H */
