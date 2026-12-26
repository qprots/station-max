#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include "ledd_config.h"
#include "ledd_http.h"
#include "ledd_json.h"

#define WG_MAX_TUNNELS 8

static char *wg_trim(char *s) {
    while (*s && isspace((unsigned char)*s)) s++;
    size_t n = strlen(s);
    while (n > 0 && isspace((unsigned char)s[n - 1])) s[--n] = '\0';
    return s;
}

static const unsigned char *find_bytes(const unsigned char *hay, size_t hlen,
                                       const char *needle, size_t nlen) {
    if (nlen == 0 || hlen < nlen) return NULL;
    for (size_t i = 0; i + nlen <= hlen; i++) {
        if (memcmp(hay + i, needle, nlen) == 0) return hay + i;
    }
    return NULL;
}

static void wg_read_prefs(char *last_tunnel, size_t lt_sz, int *remote_ctrl) {
    last_tunnel[0] = '\0';
    *remote_ctrl = 0;
    FILE *f = fopen(WG_PREFS_PATH, "rb");
    if (!f) return;
    unsigned char buf[4096];
    size_t n = fread(buf, 1, sizeof(buf), f);
    fclose(f);

    const char *k_last = "last_used_tunnel";
    size_t kl = strlen(k_last);
    const unsigned char *p = find_bytes(buf, n, k_last, kl);
    if (p) {
        size_t off = (size_t)(p - buf) + kl;
        if (off + 4 <= n && buf[off] == 0x12 && buf[off + 2] == 0x2a) {
            size_t slen = buf[off + 3];
            if (off + 4 + slen <= n && slen < lt_sz) {
                memcpy(last_tunnel, buf + off + 4, slen);
                last_tunnel[slen] = '\0';
            }
        }
    }

    const char *k_rc = "allow_remote_control_intents";
    size_t krl = strlen(k_rc);
    const unsigned char *pr = find_bytes(buf, n, k_rc, krl);
    if (pr) {
        size_t off = (size_t)(pr - buf) + krl;
        if (off + 4 <= n && buf[off] == 0x12 && buf[off + 1] == 0x02 && buf[off + 2] == 0x08) {
            *remote_ctrl = (buf[off + 3] != 0) ? 1 : 0;
        }
    }
}

static int wg_scan_tunnels(char names[WG_MAX_TUNNELS][64], int *out_n,
                           char *sel, size_t sel_sz, int *remote_ctrl) {
    *out_n = 0;
    sel[0] = '\0';
    char last_tun[64] = "";
    wg_read_prefs(last_tun, sizeof(last_tun), remote_ctrl);

    DIR *d = opendir(WG_CONF_DIR);
    if (!d) return 0;
    struct dirent *de;
    while ((de = readdir(d)) != NULL && *out_n < WG_MAX_TUNNELS) {
        if (de->d_name[0] == '.') continue;
        size_t l = strlen(de->d_name);
        if (l <= 5 || strcmp(de->d_name + l - 5, ".conf") != 0) continue;
        size_t base = l - 5;
        if (base >= 64) base = 63;
        memcpy(names[*out_n], de->d_name, base);
        names[*out_n][base] = '\0';
        (*out_n)++;
    }
    closedir(d);

    for (int i = 0; i < *out_n; i++) {
        if (last_tun[0] && strcmp(names[i], last_tun) == 0) {
            snprintf(sel, sel_sz, "%s", names[i]);
            return 1;
        }
    }
    if (*out_n > 0) snprintf(sel, sel_sz, "%s", names[0]);
    return 1;
}

static void wg_parse_conf_meta(const char *tunnel, char *addr, size_t addr_sz,
                               char *ep, size_t ep_sz, char *dns, size_t dns_sz, int *mtu) {
    addr[0] = '\0'; ep[0] = '\0'; dns[0] = '\0'; *mtu = 0;
    if (!tunnel[0] || strchr(tunnel, '/') || strstr(tunnel, "..")) return;
    char path[192];
    snprintf(path, sizeof(path), "%s/%s.conf", WG_CONF_DIR, tunnel);
    FILE *f = fopen(path, "r");
    if (!f) return;
    char line[256];
    while (fgets(line, sizeof(line), f)) {
        char *eq = strchr(line, '=');
        if (!eq) continue;
        *eq = '\0';
        char *k = wg_trim(line);
        char *v = wg_trim(eq + 1);
        /* Deliberately skip PrivateKey and PresharedKey */
        if (strcasecmp(k, "Address") == 0) snprintf(addr, addr_sz, "%s", v);
        else if (strcasecmp(k, "Endpoint") == 0) snprintf(ep, ep_sz, "%s", v);
        else if (strcasecmp(k, "DNS") == 0) snprintf(dns, dns_sz, "%s", v);
        else if (strcasecmp(k, "MTU") == 0) {
            long m = strtol(v, NULL, 10);
            *mtu = (m > 0 && m <= 65535) ? (int)m : 0;
        }
    }
    fclose(f);
}

void handle_http_wireguard(int cfd) {
    char names[WG_MAX_TUNNELS][64], tunnel[64] = "", iface[32] = "", ip[64] = "";
    char addr[128] = "", ep[128] = "", peer_ep[128] = "", dns[128] = "";
    int count = 0, remote_ctrl = 0, mtu = 0;
    int installed = wg_scan_tunnels(names, &count, tunnel, sizeof(tunnel), &remote_ctrl);
    wg_parse_conf_meta(tunnel, addr, sizeof(addr), ep, sizeof(ep), dns, sizeof(dns), &mtu);
    int active = wg_find_active_iface(iface, sizeof(iface), ip, sizeof(ip));
    long long hs_sec = 0, hs_age = -1;
    unsigned long long rx = 0, tx = 0;
    if (active) {
        wg_query_uapi(iface, peer_ep, sizeof(peer_ep), &hs_sec, &rx, &tx);
        if (hs_sec > 0) {
            long long now_s = (long long)time(NULL);
            hs_age = (now_s >= hs_sec) ? (now_s - hs_sec) : 0;
        }
    }
    char t_list[640] = "", esc[256];
    size_t pos = 0;
    for (int i = 0; i < count && pos + 80 < sizeof(t_list); i++) {
        json_escape_str(names[i], esc, sizeof(esc));
        int n = snprintf(t_list + pos, sizeof(t_list) - pos, "%s\"%s\"", i ? "," : "", esc);
        if (n > 0 && (size_t)n < sizeof(t_list) - pos) pos += (size_t)n;
        else { pos = sizeof(t_list) - 1; break; }
    }
    char e_tun[128], e_if[64], e_ip[128], e_addr[256], e_ep[256], e_pep[256], e_dns[256];
    json_escape_str(tunnel, e_tun, sizeof(e_tun));
    json_escape_str(iface, e_if, sizeof(e_if));
    json_escape_str(ip, e_ip, sizeof(e_ip));
    json_escape_str(addr, e_addr, sizeof(e_addr));
    json_escape_str(ep, e_ep, sizeof(e_ep));
    json_escape_str(peer_ep, e_pep, sizeof(e_pep));
    json_escape_str(dns, e_dns, sizeof(e_dns));

    char resp[2048];
    snprintf(resp, sizeof(resp),
        "{\"ok\":true,\"installed\":%s,\"active\":%s,\"tunnel\":\"%s\",\"tunnels\":[%s],"
        "\"interface\":\"%s\",\"ip\":\"%s\",\"address\":\"%s\",\"endpoint\":\"%s\","
        "\"peerEndpoint\":\"%s\",\"dns\":\"%s\",\"mtu\":%d,"
        "\"lastHandshakeSec\":%lld,\"handshakeAgeSec\":%lld,"
        "\"rxBytes\":%llu,\"txBytes\":%llu,\"remoteControl\":%s}",
        installed ? "true" : "false", active ? "true" : "false", e_tun, t_list,
        e_if, e_ip, e_addr, e_ep, e_pep, e_dns, mtu, hs_sec, hs_age, rx, tx,
        remote_ctrl ? "true" : "false");
    send_http_json(cfd, 200, "OK", resp);
}
