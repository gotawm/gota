/* SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef GOTA_EXPERIMENT_BRIDGE_H
#define GOTA_EXPERIMENT_BRIDGE_H
#include <stdbool.h>
#include <stdint.h>

struct gota_probe;
enum gota_event { GOTA_INITIAL_COMMIT, GOTA_MAP, GOTA_UNMAP, GOTA_DESTROY,
    GOTA_CREATED, GOTA_OUTPUT_ADDED, GOTA_OUTPUT_REMOVED };
struct gota_probe *gota_probe_create(uintptr_t handle);
const char *gota_probe_error(struct gota_probe *probe);
const char *gota_probe_socket(struct gota_probe *probe);
bool gota_probe_start(struct gota_probe *probe);
bool gota_probe_dispatch(struct gota_probe *probe);
bool gota_probe_configure(struct gota_probe *probe, uint64_t id, int width, int height);
uint64_t gota_probe_frames(struct gota_probe *probe);
void gota_probe_destroy(struct gota_probe *probe);
extern void gotaProbeEvent(uintptr_t handle, int event, uint64_t id);
#endif
