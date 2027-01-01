#include <stdio.h>
#include <string.h>
#include <sys/stat.h>
#include "ledd_config.h"
#include "ledd_http.h"
#include "ledd_json.h"
#include "ledd_util.h"

void handle_http_roomcal_get(int cfd) {
    char resp[ROOMCAL_RESP_SIZE];
    const char *argv[] = { ROOMCAL_BIN, "--status", NULL };
    if (run_argv_as_shell(argv, resp, sizeof(resp), 0) == 0 && resp[0] == '{') {
        send_http_json(cfd, 200, "OK", resp);
    } else {
        send_http_json(cfd, 500, "Error", "{\"ok\":false,\"error\":\"station-roomcal unavailable\"}");
    }
}

static int run_roomcal_apply(int has_en, int en_val, const char *mode, const char *target,
                             char *resp, size_t resp_sz) {
    const char *argv[10];
    int k = 0;
    argv[k++] = ROOMCAL_BIN;
    argv[k++] = "--apply";
    if (has_en) {
        argv[k++] = "--enabled";
        argv[k++] = en_val ? "1" : "0";
    }
    if (mode[0]) {
        argv[k++] = "--mode";
        argv[k++] = mode;
    }
    if (target[0]) {
        argv[k++] = "--target";
        argv[k++] = target;
    }
    argv[k] = NULL;
    log_msg("roomcal -> apply en=%d mode=%s target=%s", has_en ? en_val : -1, mode, target);
    return run_argv_as_shell(argv, resp, resp_sz, 0);
}

void handle_http_roomcal_post(int cfd, const char *body) {
    char action[32] = "", mode[32] = "", target[32] = "", cap_path[256] = "";
    int en_val = 1;
    json_get_str(body, "action", action, sizeof(action));
    json_get_str(body, "mode", mode, sizeof(mode));
    json_get_str(body, "target", target, sizeof(target));
    json_get_str(body, "capturePath", cap_path, sizeof(cap_path));
    int has_en = json_get_bool(body, "enabled", &en_val);

    char resp[ROOMCAL_RESP_SIZE];
    resp[0] = '\0';
    int rc = -1;

    if (strcmp(action, "reset") == 0) {
        const char *argv[] = { ROOMCAL_BIN, "--reset", NULL };
        log_msg("roomcal -> reset");
        rc = run_argv_as_shell(argv, resp, sizeof(resp), 0);
    } else if (strcmp(action, "capture_analyze") == 0) {
        const char *tgt = target[0] ? target : "balanced";
        const char *argv[] = { ROOMCAL_BIN, "--capture-analyze", "--target", tgt, NULL };
        log_msg("roomcal -> capture_analyze target=%s", tgt);
        rc = run_argv_as_shell(argv, resp, sizeof(resp), 0);
        log_msg("roomcal -> capture_analyze rc=%d", rc);
    } else if (strcmp(action, "analyze") == 0) {
        if (strncmp(cap_path, "/data/", 6) != 0 || strstr(cap_path, "..") != NULL) {
            send_http_json(cfd, 400, "Bad Request", "{\"ok\":false,\"error\":\"Invalid capture path\"}");
            return;
        }
        const char *tgt = target[0] ? target : "balanced";
        const char *argv[] = { ROOMCAL_BIN, "--analyze", cap_path, "--target", tgt, NULL };
        log_msg("roomcal -> analyze %s target=%s", cap_path, tgt);
        rc = run_argv_as_shell(argv, resp, sizeof(resp), 0);
    } else if (strcmp(action, "custom_peq") == 0) {
        mkdir(ROOMCAL_DIR, 0755);
        FILE *cf = fopen(ROOMCAL_CUSTOM_PATH, "w");
        if (cf) {
            fwrite(body, 1, strlen(body), cf);
            fclose(cf);
        }
        const char *argv[] = { ROOMCAL_BIN, "--apply", "--enabled", "1", "--mode", "custom", NULL };
        log_msg("roomcal -> custom_peq");
        rc = run_argv_as_shell(argv, resp, sizeof(resp), 0);
    } else if (strcmp(action, "apply") == 0) {
        rc = run_roomcal_apply(has_en, en_val, mode, target, resp, sizeof(resp));
    } else {
        send_http_json(cfd, 400, "Bad Request", "{\"ok\":false,\"error\":\"Unknown roomcal action\"}");
        return;
    }

    if (resp[0] == '{') {
        send_http_json(cfd, rc == 0 ? 200 : 500, rc == 0 ? "OK" : "Error", resp);
    } else {
        send_http_json(cfd, 500, "Error", "{\"ok\":false,\"error\":\"station-roomcal failed\"}");
    }
}
