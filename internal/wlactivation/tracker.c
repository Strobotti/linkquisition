//go:build linux && cgo

// A small xdg-activation-v1 client that shares the application's wl_display.
//
// Compositors such as KWin only honour an activation token when it carries the
// serial of the user's latest input event, but GLFW keeps that serial private.
// The tracker therefore binds its own wl_seat on a private event queue: the
// compositor delivers pointer and keyboard events to every wl_pointer and
// wl_keyboard the client created, so the tracker sees the same serials as GLFW.
// Using a private queue keeps all of this out of GLFW's event dispatching.

#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include <wayland-client.h>

#include "tracker.h"
#include "xdg_activation_v1_protocol.h"

// Requesting fewer protocol versions keeps the set of events to handle small.
#define LQ_SEAT_VERSION 1
#define LQ_ACTIVATION_VERSION 1
#define LQ_TOKEN_ROUNDTRIPS 3

struct lq_tracker {
	struct wl_display *display;
	struct wl_event_queue *queue;
	struct wl_display *wrapper;
	struct wl_registry *registry;
	struct wl_seat *seat;
	struct wl_pointer *pointer;
	struct wl_keyboard *keyboard;
	struct xdg_activation_v1 *activation;
	uint32_t serial;
};

static void pointer_enter(void *data, struct wl_pointer *pointer, uint32_t serial,
		struct wl_surface *surface, wl_fixed_t x, wl_fixed_t y) {}

static void pointer_leave(void *data, struct wl_pointer *pointer, uint32_t serial,
		struct wl_surface *surface) {}

static void pointer_motion(void *data, struct wl_pointer *pointer, uint32_t time,
		wl_fixed_t x, wl_fixed_t y) {}

static void pointer_button(void *data, struct wl_pointer *pointer, uint32_t serial,
		uint32_t time, uint32_t button, uint32_t state) {
	((struct lq_tracker *)data)->serial = serial;
}

static void pointer_axis(void *data, struct wl_pointer *pointer, uint32_t time,
		uint32_t axis, wl_fixed_t value) {}

static const struct wl_pointer_listener pointer_listener = {
	.enter = pointer_enter,
	.leave = pointer_leave,
	.motion = pointer_motion,
	.button = pointer_button,
	.axis = pointer_axis,
};

static void keyboard_keymap(void *data, struct wl_keyboard *keyboard, uint32_t format,
		int32_t fd, uint32_t size) {
	close(fd);
}

static void keyboard_enter(void *data, struct wl_keyboard *keyboard, uint32_t serial,
		struct wl_surface *surface, struct wl_array *keys) {}

static void keyboard_leave(void *data, struct wl_keyboard *keyboard, uint32_t serial,
		struct wl_surface *surface) {}

static void keyboard_key(void *data, struct wl_keyboard *keyboard, uint32_t serial,
		uint32_t time, uint32_t key, uint32_t state) {
	((struct lq_tracker *)data)->serial = serial;
}

static void keyboard_modifiers(void *data, struct wl_keyboard *keyboard, uint32_t serial,
		uint32_t depressed, uint32_t latched, uint32_t locked, uint32_t group) {}

static const struct wl_keyboard_listener keyboard_listener = {
	.keymap = keyboard_keymap,
	.enter = keyboard_enter,
	.leave = keyboard_leave,
	.key = keyboard_key,
	.modifiers = keyboard_modifiers,
};

static void seat_capabilities(void *data, struct wl_seat *seat, uint32_t caps) {
	struct lq_tracker *tracker = data;

	if ((caps & WL_SEAT_CAPABILITY_POINTER) && !tracker->pointer) {
		tracker->pointer = wl_seat_get_pointer(seat);
		wl_pointer_add_listener(tracker->pointer, &pointer_listener, tracker);
	} else if (!(caps & WL_SEAT_CAPABILITY_POINTER) && tracker->pointer) {
		wl_pointer_destroy(tracker->pointer);
		tracker->pointer = NULL;
	}

	if ((caps & WL_SEAT_CAPABILITY_KEYBOARD) && !tracker->keyboard) {
		tracker->keyboard = wl_seat_get_keyboard(seat);
		wl_keyboard_add_listener(tracker->keyboard, &keyboard_listener, tracker);
	} else if (!(caps & WL_SEAT_CAPABILITY_KEYBOARD) && tracker->keyboard) {
		wl_keyboard_destroy(tracker->keyboard);
		tracker->keyboard = NULL;
	}
}

static const struct wl_seat_listener seat_listener = {
	.capabilities = seat_capabilities,
};

static void registry_global(void *data, struct wl_registry *registry, uint32_t name,
		const char *interface, uint32_t version) {
	struct lq_tracker *tracker = data;

	if (strcmp(interface, wl_seat_interface.name) == 0 && !tracker->seat) {
		tracker->seat = wl_registry_bind(registry, name, &wl_seat_interface, LQ_SEAT_VERSION);
		wl_seat_add_listener(tracker->seat, &seat_listener, tracker);
	} else if (strcmp(interface, lq_xdg_activation_v1_interface.name) == 0 && !tracker->activation) {
		tracker->activation = wl_registry_bind(registry, name, &lq_xdg_activation_v1_interface,
				LQ_ACTIVATION_VERSION);
	}
}

static void registry_global_remove(void *data, struct wl_registry *registry, uint32_t name) {}

static const struct wl_registry_listener registry_listener = {
	.global = registry_global,
	.global_remove = registry_global_remove,
};

struct lq_token_result {
	char *token;
	int done;
};

static void token_done(void *data, struct xdg_activation_token_v1 *token, const char *value) {
	struct lq_token_result *result = data;

	result->token = strdup(value);
	result->done = 1;
}

static const struct xdg_activation_token_v1_listener token_listener = {
	.done = token_done,
};

struct lq_tracker *lq_tracker_new(struct wl_display *display) {
	struct lq_tracker *tracker;

	if (!display) {
		return NULL;
	}

	tracker = calloc(1, sizeof(*tracker));
	if (!tracker) {
		return NULL;
	}

	tracker->display = display;
	tracker->queue = wl_display_create_queue(display);
	tracker->wrapper = wl_proxy_create_wrapper(display);
	if (!tracker->queue || !tracker->wrapper) {
		lq_tracker_destroy(tracker);
		return NULL;
	}
	wl_proxy_set_queue((struct wl_proxy *)tracker->wrapper, tracker->queue);

	tracker->registry = wl_display_get_registry(tracker->wrapper);
	wl_registry_add_listener(tracker->registry, &registry_listener, tracker);

	// The first roundtrip announces the globals, the second the seat capabilities.
	if (wl_display_roundtrip_queue(display, tracker->queue) < 0
			|| wl_display_roundtrip_queue(display, tracker->queue) < 0
			|| !tracker->activation) {
		lq_tracker_destroy(tracker);
		return NULL;
	}

	return tracker;
}

void lq_tracker_dispatch(struct lq_tracker *tracker) {
	wl_display_dispatch_queue_pending(tracker->display, tracker->queue);
}

char *lq_tracker_request_token(struct lq_tracker *tracker, uintptr_t surface, const char *app_id) {
	struct xdg_activation_token_v1 *token;
	struct lq_token_result result = {0};
	int i;

	// Pick up the serial of the input event that led to this request: the roundtrip
	// guarantees that every event the compositor sent before it is on our queue.
	if (wl_display_roundtrip_queue(tracker->display, tracker->queue) < 0) {
		return NULL;
	}

	token = xdg_activation_v1_get_activation_token(tracker->activation);
	xdg_activation_token_v1_add_listener(token, &token_listener, &result);
	if (tracker->seat && tracker->serial) {
		xdg_activation_token_v1_set_serial(token, tracker->serial, tracker->seat);
	}
	if (surface) {
		xdg_activation_token_v1_set_surface(token, (struct wl_surface *)surface);
	}
	if (app_id && *app_id) {
		xdg_activation_token_v1_set_app_id(token, app_id);
	}
	xdg_activation_token_v1_commit(token);

	for (i = 0; i < LQ_TOKEN_ROUNDTRIPS && !result.done; i++) {
		if (wl_display_roundtrip_queue(tracker->display, tracker->queue) < 0) {
			break;
		}
	}

	xdg_activation_token_v1_destroy(token);

	return result.token;
}

void lq_tracker_destroy(struct lq_tracker *tracker) {
	if (!tracker) {
		return;
	}
	if (tracker->pointer) {
		wl_pointer_destroy(tracker->pointer);
	}
	if (tracker->keyboard) {
		wl_keyboard_destroy(tracker->keyboard);
	}
	if (tracker->seat) {
		wl_seat_destroy(tracker->seat);
	}
	if (tracker->activation) {
		xdg_activation_v1_destroy(tracker->activation);
	}
	if (tracker->registry) {
		wl_registry_destroy(tracker->registry);
	}
	if (tracker->wrapper) {
		wl_proxy_wrapper_destroy(tracker->wrapper);
	}
	if (tracker->queue) {
		wl_event_queue_destroy(tracker->queue);
	}
	free(tracker);
}
