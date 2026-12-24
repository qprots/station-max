#define _GNU_SOURCE
#include <arpa/inet.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <netinet/in.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/un.h>
#include <unistd.h>
#include "ledd_config.h"
#include "ledd_http.h"

int wg_find_active_iface(char *iface_out, size_t if_sz, char *ip_out, size_t ip_sz) {
    iface_out[0] = '\0';
    ip_out[0] = '\0';
    struct ifaddrs *ifas = NULL;
    if (getifaddrs(&ifas) != 0) return 0;

    int found = 0;
    for (struct ifaddrs *ifa = ifas; ifa != NULL; ifa = ifa->ifa_next) {
        if (!ifa->ifa_addr || ifa->ifa_addr->sa_family != AF_INET) continue;
        if (!(ifa->ifa_flags & IFF_UP)) continue;
        const char *nm = ifa->ifa_name;
        if (strncmp(nm, "tun", 3) != 0 && strncmp(nm, "wg", 2) != 0) continue;

        struct sockaddr_in *sin = (struct sockaddr_in *)ifa->ifa_addr;
        char ipbuf[INET_ADDRSTRLEN] = "";
        if (!inet_ntop(AF_INET, &sin->sin_addr, ipbuf, sizeof(ipbuf))) continue;

        char spath[192];
        snprintf(spath, sizeof(spath), "%s/%s.sock", WG_SOCK_DIR, nm);
        if (!found || access(spath, F_OK) == 0) {
            snprintf(iface_out, if_sz, "%s", nm);
            snprintf(ip_out, ip_sz, "%s", ipbuf);
            found = 1;
            if (access(spath, F_OK) == 0) break;
        }
    }
    freeifaddrs(ifas);
    return found;
}

static unsigned long long wg_read_sys_stat(const char *iface, const char *metric) {
    char path[128];
    snprintf(path, sizeof(path), "/sys/class/net/%s/statistics/%s", iface, metric);
    FILE *f = fopen(path, "r");
    if (!f) return 0ULL;
    unsigned long long val = 0ULL;
    (void)fscanf(f, "%llu", &val);
    fclose(f);
    return val;
}

void wg_query_uapi(const char *iface, char *peer_ep, size_t ep_sz,
                   long long *hs_sec, unsigned long long *rx, unsigned long long *tx) {
    peer_ep[0] = '\0';
    *hs_sec = 0;
    *rx = 0;
    *tx = 0;
    if (!iface[0]) return;

    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd >= 0) {
        struct timeval tv = { .tv_sec = 0, .tv_usec = 400000 };
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
        setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));

        struct sockaddr_un addr;
        memset(&addr, 0, sizeof(addr));
        addr.sun_family = AF_UNIX;
        snprintf(addr.sun_path, sizeof(addr.sun_path), "%s/%s.sock", WG_SOCK_DIR, iface);

        if (connect(fd, (struct sockaddr *)&addr, sizeof(addr)) == 0 &&
            write(fd, "get=1\n\n", 7) == 7) {
            char buf[2048];
            ssize_t total = 0, r;
            while (total < (ssize_t)sizeof(buf) - 1 &&
                   (r = read(fd, buf + total, sizeof(buf) - 1 - (size_t)total)) > 0) {
                total += r;
                buf[total] = '\0';
                if (strstr(buf, "\n\n") || strstr(buf, "errno=")) break;
            }
            buf[total] = '\0';
            char *saveptr = NULL;
            char *line = strtok_r(buf, "\n", &saveptr);
            while (line) {
                if (strncmp(line, "endpoint=", 9) == 0) {
                    snprintf(peer_ep, ep_sz, "%s", line + 9);
                } else if (strncmp(line, "last_handshake_time_sec=", 24) == 0) {
                    *hs_sec = strtoll(line + 24, NULL, 10);
                } else if (strncmp(line, "rx_bytes=", 9) == 0) {
                    *rx = strtoull(line + 9, NULL, 10);
                } else if (strncmp(line, "tx_bytes=", 9) == 0) {
                    *tx = strtoull(line + 9, NULL, 10);
                }
                line = strtok_r(NULL, "\n", &saveptr);
            }
        }
        close(fd);
    }

    if (*rx == 0 && *tx == 0) {
        *rx = wg_read_sys_stat(iface, "rx_bytes");
        *tx = wg_read_sys_stat(iface, "tx_bytes");
    }
}
