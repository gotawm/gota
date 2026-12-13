//go:build linux && cgo && (wlroots || wlroots_poc)

/* SPDX-License-Identifier: GPL-3.0-or-later */
#define _POSIX_C_SOURCE 200809L
#include "bridge.h"
#include <stdlib.h>
#include <time.h>
#include <wayland-server-core.h>
#include <wlr/backend/wayland.h>
#include <wlr/render/allocator.h>
#include <wlr/render/wlr_renderer.h>
#include <wlr/types/wlr_compositor.h>
#include <wlr/types/wlr_data_device.h>
#include <wlr/types/wlr_scene.h>
#include <wlr/types/wlr_seat.h>
#include <wlr/types/wlr_subcompositor.h>
#include <wlr/types/wlr_xdg_shell.h>
#include <wlr/version.h>

#if WLR_VERSION_MAJOR != 0 || WLR_VERSION_MINOR != 20 || WLR_VERSION_MICRO != 2
#error "This backend requires wlroots 0.20.2 headers"
#endif

struct probe_view {
    struct wl_list link;
    struct gota_probe *probe;
    struct wlr_xdg_toplevel *toplevel; /* Borrowed until destroy. */
    struct wlr_scene_tree *tree;
    uint64_t id;
    struct wl_listener commit, map, unmap, destroy;
};

struct gota_probe {
    uintptr_t handle; /* Integer cgo.Handle; never a Go pointer. */
    struct wl_display *display;
    struct wlr_backend *backend;
    struct wlr_renderer *renderer;
    struct wlr_allocator *allocator;
    struct wlr_scene *scene;
    struct wlr_output *output; /* Owned by backend. One output only. */
    struct wlr_scene_output *scene_output; /* Owned by scene/output. */
    struct wl_listener new_output, backend_destroy, frame, request_state, output_destroy;
    struct wl_listener new_toplevel;
    struct wl_list views;
    uint64_t next_id, frames;
    const char *socket, *error;
    bool closing;
};

static void view_commit(struct wl_listener *listener, void *data) {
    struct probe_view *view = wl_container_of(listener, view, commit);
    if (view->toplevel->base->initial_commit) {
        gotaProbeEvent(view->probe->handle, GOTA_INITIAL_COMMIT, view->id);
    }
}

static void view_map(struct wl_listener *listener, void *data) {
    struct probe_view *view = wl_container_of(listener, view, map);
    gotaProbeEvent(view->probe->handle, GOTA_MAP, view->id);
}

static void view_unmap(struct wl_listener *listener, void *data) {
    struct probe_view *view = wl_container_of(listener, view, unmap);
    gotaProbeEvent(view->probe->handle, GOTA_UNMAP, view->id);
}

static void view_destroy(struct wl_listener *listener, void *data) {
    struct probe_view *view = wl_container_of(listener, view, destroy);
    wl_list_remove(&view->commit.link);
    wl_list_remove(&view->map.link);
    wl_list_remove(&view->unmap.link);
    wl_list_remove(&view->destroy.link);
    wl_list_remove(&view->link);
    wlr_scene_node_destroy(&view->tree->node);
    gotaProbeEvent(view->probe->handle, GOTA_DESTROY, view->id);
    free(view);
}

static void new_toplevel(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, new_toplevel);
    struct probe_view *view = calloc(1, sizeof(*view));
    if (!view) {
        probe->error = "allocate native toplevel context";
        return;
    }
    view->probe = probe;
    view->toplevel = data;
    view->id = ++probe->next_id;
    view->tree = wlr_scene_xdg_surface_create(&probe->scene->tree, view->toplevel->base);
    if (!view->tree) {
        free(view);
        probe->error = "create xdg scene tree";
        return;
    }
    wl_list_insert(&probe->views, &view->link);
    view->commit.notify = view_commit;
    wl_signal_add(&view->toplevel->base->surface->events.commit, &view->commit);
    view->map.notify = view_map;
    wl_signal_add(&view->toplevel->base->surface->events.map, &view->map);
    view->unmap.notify = view_unmap;
    wl_signal_add(&view->toplevel->base->surface->events.unmap, &view->unmap);
    view->destroy.notify = view_destroy;
    wl_signal_add(&view->toplevel->events.destroy, &view->destroy);
    gotaProbeEvent(probe->handle, GOTA_CREATED, view->id);
}

static void output_frame(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, frame);
    if (!wlr_scene_output_commit(probe->scene_output, NULL)) {
        probe->error = "commit scene output";
        return;
    }
    probe->frames++;
    struct timespec now;
    clock_gettime(CLOCK_MONOTONIC, &now);
    wlr_scene_output_send_frame_done(probe->scene_output, &now);
}

static void output_request_state(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, request_state);
    struct wlr_output_event_request_state *event = data;
    if (!wlr_output_commit_state(probe->output, event->state)) {
        probe->error = "apply nested output state";
    }
}

static void output_destroy(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, output_destroy);
    wl_list_remove(&probe->frame.link);
    wl_list_remove(&probe->request_state.link);
    wl_list_remove(&probe->output_destroy.link);
    probe->output = NULL;
    probe->scene_output = NULL;
    gotaProbeEvent(probe->handle, GOTA_OUTPUT_REMOVED, 1);
    if (!probe->closing) probe->error = "nested output closed";
}

static void new_output(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, new_output);
    struct wlr_output *output = data;
    if (probe->output || !wlr_output_init_render(output, probe->allocator, probe->renderer)) {
        probe->error = "initialize single nested output rendering";
        return;
    }
    probe->output = output;
    probe->frame.notify = output_frame;
    wl_signal_add(&output->events.frame, &probe->frame);
    probe->request_state.notify = output_request_state;
    wl_signal_add(&output->events.request_state, &probe->request_state);
    probe->output_destroy.notify = output_destroy;
    wl_signal_add(&output->events.destroy, &probe->output_destroy);
    probe->scene_output = wlr_scene_output_create(probe->scene, output);
    if (!probe->scene_output) {
        probe->error = "create scene output";
        return;
    }
    wlr_output_create_global(output, probe->display);
    wlr_wl_output_set_title(output, "Gota nested Wayland (no input)");
    struct wlr_output_state state;
    wlr_output_state_init(&state);
    wlr_output_state_set_enabled(&state, true);
    if (!wlr_output_commit_state(output, &state)) probe->error = "enable nested output";
    wlr_output_state_finish(&state);
    if (!probe->error) gotaProbeEvent(probe->handle, GOTA_OUTPUT_ADDED, 1);
}

static void backend_destroy(struct wl_listener *listener, void *data) {
    struct gota_probe *probe = wl_container_of(listener, probe, backend_destroy);
    wl_list_remove(&probe->new_output.link);
    wl_list_remove(&probe->backend_destroy.link);
    probe->backend = NULL;
    if (!probe->closing) probe->error = "host Wayland backend disconnected";
}

struct gota_probe *gota_probe_create(uintptr_t handle) {
    struct gota_probe *probe = calloc(1, sizeof(*probe));
    if (!probe) return NULL;
    probe->handle = handle;
    wl_list_init(&probe->views);
    wl_list_init(&probe->new_toplevel.link);
    probe->error = "create Wayland display";
    if (!(probe->display = wl_display_create())) return probe;
    probe->error = "connect nested Wayland backend (check host WAYLAND_DISPLAY)";
    probe->backend = wlr_wl_backend_create(wl_display_get_event_loop(probe->display), NULL);
    if (!probe->backend) return probe;
    probe->backend_destroy.notify = backend_destroy;
    wl_signal_add(&probe->backend->events.destroy, &probe->backend_destroy);
    probe->new_output.notify = new_output;
    wl_signal_add(&probe->backend->events.new_output, &probe->new_output);
    probe->error = "create renderer (try WLR_RENDERER=pixman)";
    if (!(probe->renderer = wlr_renderer_autocreate(probe->backend))) return probe;
    probe->error = "initialize renderer Wayland globals";
    if (!wlr_renderer_init_wl_display(probe->renderer, probe->display)) return probe;
    probe->error = "create compatible allocator";
    probe->allocator = wlr_allocator_autocreate(probe->backend, probe->renderer);
    if (!probe->allocator) return probe;
    probe->error = "create compositor globals";
    if (!wlr_compositor_create(probe->display, 5, probe->renderer) ||
            !wlr_subcompositor_create(probe->display) ||
            !wlr_data_device_manager_create(probe->display) ||
            !wlr_seat_create(probe->display, "seat0")) return probe;
    probe->error = "create scene";
    if (!(probe->scene = wlr_scene_create())) return probe;
    probe->error = "create xdg-shell global";
    struct wlr_xdg_shell *shell = wlr_xdg_shell_create(probe->display, 3);
    if (!shell) return probe;
    probe->new_toplevel.notify = new_toplevel;
    wl_signal_add(&shell->events.new_toplevel, &probe->new_toplevel);
    probe->error = "create distinct Wayland socket (check XDG_RUNTIME_DIR permissions)";
    if (!(probe->socket = wl_display_add_socket_auto(probe->display))) return probe;
    probe->error = NULL;
    return probe;
}

bool gota_probe_start(struct gota_probe *probe) {
    /* Before start this queues one output and deliberately returns NULL. */
    wlr_wl_output_create(probe->backend);
    if (!wlr_backend_start(probe->backend)) probe->error = "start nested Wayland backend";
    if (!probe->error && !probe->output) probe->error = "backend produced no output";
    return probe->error == NULL;
}

const char *gota_probe_error(struct gota_probe *probe) { return probe->error; }
const char *gota_probe_socket(struct gota_probe *probe) { return probe->socket; }
uint64_t gota_probe_frames(struct gota_probe *probe) { return probe->frames; }

bool gota_probe_dispatch(struct gota_probe *probe) {
    wl_display_flush_clients(probe->display);
    if (wl_event_loop_dispatch(wl_display_get_event_loop(probe->display), 50) < 0) {
        probe->error = "dispatch Wayland event loop";
    }
    return probe->error == NULL;
}

bool gota_probe_configure(struct gota_probe *probe, uint64_t id, int width, int height) {
    struct probe_view *view;
    wl_list_for_each(view, &probe->views, link) {
        if (view->id == id) {
            wlr_xdg_toplevel_set_size(view->toplevel, width, height);
            return true;
        }
    }
    return false;
}

void gota_probe_destroy(struct gota_probe *probe) {
    if (!probe) return;
    probe->closing = true;
    /* Destroy clients while their listeners and Go handle remain valid. */
    if (probe->display) wl_display_destroy_clients(probe->display);
    wl_list_remove(&probe->new_toplevel.link);
    if (probe->scene) wlr_scene_node_destroy(&probe->scene->tree.node);
    if (probe->backend) wlr_backend_destroy(probe->backend);
    if (probe->allocator) wlr_allocator_destroy(probe->allocator);
    if (probe->renderer) wlr_renderer_destroy(probe->renderer);
    if (probe->display) wl_display_destroy(probe->display);
    free(probe);
}
