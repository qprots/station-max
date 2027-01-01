#ifndef LEDD_JSON_H
#define LEDD_JSON_H

#include <stddef.h>

void json_escape_str(const char *src, char *dst, size_t dst_sz);
const char *json_find_value(const char *json, const char *key);
int json_get_int(const char *json, const char *key, int *out_v);
int json_get_bool(const char *json, const char *key, int *out_v);
int json_get_str(const char *json, const char *key, char *out_s, size_t out_sz);

#endif /* LEDD_JSON_H */
