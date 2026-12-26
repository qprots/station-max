#include <stdio.h>
#include <string.h>
#include <time.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_input.h"
#include "ledd_state.h"
#include "ledd_util.h"

static uint64_t wall_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_REALTIME, &ts);
    return (uint64_t)ts.tv_sec * 1000ULL + (uint64_t)ts.tv_nsec / 1000000ULL;
}

static CharlotteState read_alice_state(void) {
    FILE *f = fopen(ALICE_STATE_PATH, "r");
    if (!f) return CH_OFFLINE;
    char name[32] = {0};
    unsigned long long expiry = 0;
    int n = fscanf(f, "%31s %llu", name, &expiry);
    fclose(f);
    if (n < 1) return CH_OFFLINE;
    if (n < 2 || expiry == 0 || wall_ms() > (uint64_t)expiry) return CH_OFFLINE;
    if (strcmp(name, "LISTENING") == 0) return CH_LISTENING;
    if (strcmp(name, "CONNECTING") == 0 || strcmp(name, "THINKING") == 0) return CH_CONNECTING;
    if (strcmp(name, "SPEAKING") == 0) return CH_SPEAKING;
    return CH_OFFLINE;
}

void *alice_state_thread(void *arg) {
    (void)arg;
    CharlotteState last = (CharlotteState)-1;
    while (g_running) {
        CharlotteState st = read_alice_state();
        if (st != last) {
            pthread_mutex_lock(&g_state.mtx);
            g_state.charlotte_state = st;
            pthread_mutex_unlock(&g_state.mtx);
            log_msg("alice animation state -> %s", charlotte_state_name(st));
            last = st;
        }
        usleep(150000);
    }
    return NULL;
}
