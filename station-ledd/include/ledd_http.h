#ifndef LEDD_HTTP_H
#define LEDD_HTTP_H

void send_http_json(int fd, int status, const char *status_text, const char *body);
void handle_http_status(int cfd);
void handle_http_control(int cfd, const char *body);
void handle_http_roomcal_get(int cfd);
void handle_http_roomcal_post(int cfd, const char *body);
void handle_http_wireguard(int cfd);
int wg_find_active_iface(char *iface_out, size_t if_sz, char *ip_out, size_t ip_sz);
void wg_query_uapi(const char *iface, char *peer_ep, size_t ep_sz,
                   long long *hs_sec, unsigned long long *rx, unsigned long long *tx);
void *http_api_thread(void *arg);

#endif /* LEDD_HTTP_H */
