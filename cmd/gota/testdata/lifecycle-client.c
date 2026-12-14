/* SPDX-License-Identifier: GPL-3.0-or-later */
/* Test client. stdin 'r' remaps the same role; 'q' destroys it. */
#define _GNU_SOURCE
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>
#include <wayland-client.h>
#include "xdg-shell-client-protocol.h"

struct client {
    struct wl_compositor *compositor;
    struct wl_shm *shm;
    struct xdg_wm_base *shell;
    bool configured, framed;
};

static void global(void *data, struct wl_registry *registry, uint32_t name,
        const char *interface, uint32_t version) {
    struct client *c = data;
    if (strcmp(interface, "wl_compositor") == 0)
        c->compositor = wl_registry_bind(registry, name, &wl_compositor_interface, 1);
    else if (strcmp(interface, "wl_shm") == 0)
        c->shm = wl_registry_bind(registry, name, &wl_shm_interface, 1);
    else if (strcmp(interface, "xdg_wm_base") == 0)
        c->shell = wl_registry_bind(registry, name, &xdg_wm_base_interface, 1);
}

static void removed(void *data, struct wl_registry *registry, uint32_t name) {}
static const struct wl_registry_listener globals = {global, removed};

static void ping(void *data, struct xdg_wm_base *shell, uint32_t serial) {
    xdg_wm_base_pong(shell, serial);
}
static const struct xdg_wm_base_listener shell_events = {ping};

static void configure(void *data, struct xdg_surface *xdg, uint32_t serial) {
    struct client *c = data;
    xdg_surface_ack_configure(xdg, serial);
    c->configured = true;
}
static const struct xdg_surface_listener surface_events = {configure};

static void frame(void *data, struct wl_callback *cb, uint32_t time) {
    struct client *c = data;
    wl_callback_destroy(cb);
    c->framed = true;
}
static const struct wl_callback_listener frame_events = {frame};

static bool wait_for(struct wl_display *display, bool *flag) {
    while (!*flag)
        if (wl_display_dispatch(display) < 0) return false;
    return true;
}

int main(void) {
    struct client c = {0};
    struct wl_display *display = wl_display_connect(NULL);
    if (!display) return 1;
    struct wl_registry *registry = wl_display_get_registry(display);
    wl_registry_add_listener(registry, &globals, &c);
    if (wl_display_roundtrip(display) < 0 || !c.compositor || !c.shm || !c.shell) return 1;
    xdg_wm_base_add_listener(c.shell, &shell_events, NULL);

    /* Immutable black XRGB pixels, shared across both mapping cycles. */
    const int size = 64 * 64 * 4;
    int fd = memfd_create("gota-test-buffer", MFD_CLOEXEC);
    if (fd < 0 || ftruncate(fd, size) < 0) return 1;
    struct wl_shm_pool *pool = wl_shm_create_pool(c.shm, fd, size);
    close(fd);
    struct wl_buffer *buffer = wl_shm_pool_create_buffer(pool, 0, 64, 64, 64*4, WL_SHM_FORMAT_XRGB8888);
    wl_shm_pool_destroy(pool);
    struct wl_surface *surface = wl_compositor_create_surface(c.compositor);
    struct xdg_surface *xdg = xdg_wm_base_get_xdg_surface(c.shell, surface);
    xdg_surface_add_listener(xdg, &surface_events, &c);
    struct xdg_toplevel *role = xdg_surface_get_toplevel(xdg);

    for (unsigned cycle = 1; ; cycle++) {
        c.configured = c.framed = false;
        wl_surface_commit(surface);
        if (!wait_for(display, &c.configured)) return 1;
        struct wl_callback *cb = wl_surface_frame(surface);
        wl_callback_add_listener(cb, &frame_events, &c);
        wl_surface_attach(surface, buffer, 0, 0);
        wl_surface_damage(surface, 0, 0, 64, 64);
        wl_surface_commit(surface);
        if (!wait_for(display, &c.framed)) return 1;
        printf("frame %u\n", cycle);
        fflush(stdout);
        int action = getchar();
        if (action == 'q') break;
        if (action != 'r') return 1;
        wl_surface_attach(surface, NULL, 0, 0);
        wl_surface_commit(surface);
    }

    xdg_toplevel_destroy(role);
    xdg_surface_destroy(xdg);
    wl_surface_destroy(surface);
    wl_buffer_destroy(buffer);
    xdg_wm_base_destroy(c.shell);
    wl_shm_destroy(c.shm);
    wl_compositor_destroy(c.compositor);
    wl_registry_destroy(registry);
    int result = wl_display_roundtrip(display);
    wl_display_disconnect(display);
    return result < 0;
}
