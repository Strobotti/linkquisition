#ifndef LQ_WLACTIVATION_TRACKER_H
#define LQ_WLACTIVATION_TRACKER_H

#include <stdint.h>

struct wl_display;
struct lq_tracker;

struct lq_tracker *lq_tracker_new(struct wl_display *display);
void lq_tracker_dispatch(struct lq_tracker *tracker);
char *lq_tracker_request_token(struct lq_tracker *tracker, uintptr_t surface, const char *app_id);
void lq_tracker_destroy(struct lq_tracker *tracker);

#endif
