#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "ledd_json.h"

void json_escape_str(const char *src, char *dst, size_t dst_sz) {
    if (!dst || dst_sz == 0) return;
    if (!src) { dst[0] = '\0'; return; }
    size_t j = 0;
    for (size_t i = 0; src[i] && j + 7 < dst_sz; i++) {
        unsigned char c = (unsigned char)src[i];
        if (c == '"' || c == '\\') {
            dst[j++] = '\\';
            dst[j++] = (char)c;
        } else if (c == '\n') {
            dst[j++] = '\\';
            dst[j++] = 'n';
        } else if (c == '\r') {
            dst[j++] = '\\';
            dst[j++] = 'r';
        } else if (c == '\t') {
            dst[j++] = '\\';
            dst[j++] = 't';
        } else if (c < 0x20) {
            int n = snprintf(dst + j, dst_sz - j, "\\u%04x", c);
            if (n > 0) j += ((size_t)n < dst_sz - j) ? (size_t)n : (dst_sz - 1 - j);
        } else {
            dst[j++] = (char)c;
        }
    }
    dst[j] = '\0';
}

const char *json_find_value(const char *json, const char *key) {
    if (!json || !key || !key[0]) return NULL;
    char pat[64];
    int pl = snprintf(pat, sizeof(pat), "\"%s\"", key);
    if (pl <= 0 || (size_t)pl >= sizeof(pat)) return NULL;
    const char *p = strstr(json, pat);
    if (!p) return NULL;
    p += strlen(pat);
    while (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n') p++;
    if (*p != ':') return NULL;
    p++;
    while (*p == ' ' || *p == '\t' || *p == '\r' || *p == '\n') p++;
    return p;
}

int json_get_int(const char *json, const char *key, int *out_v) {
    const char *p = json_find_value(json, key);
    if (!p) return 0;
    char *endp = NULL;
    long v = strtol(p, &endp, 10);
    if (endp == p) return 0;
    *out_v = (int)v;
    return 1;
}

int json_get_bool(const char *json, const char *key, int *out_v) {
    const char *p = json_find_value(json, key);
    if (!p) return 0;
    if (strncmp(p, "true", 4) == 0) {
        *out_v = 1;
        return 1;
    }
    if (strncmp(p, "false", 5) == 0) {
        *out_v = 0;
        return 1;
    }
    return 0;
}

int json_get_str(const char *json, const char *key, char *out_s, size_t out_sz) {
    if (!out_s || out_sz == 0) return 0;
    const char *p = json_find_value(json, key);
    if (!p || *p != '"') return 0;
    p++;
    size_t i = 0;
    while (*p && *p != '"' && i + 1 < out_sz) {
        if (*p == '\\' && p[1]) p++;
        out_s[i++] = *p++;
    }
    out_s[i] = '\0';
    return 1;
}
