# Gota

**Simple by default. Powerful by choice.**

Gota is an experimental, modular Wayland compositor written in Go, designed to make tiling window management accessible without sacrificing flexibility, performance, or customization.

## Vision

Gota aims to bridge the gap between minimal window managers and fully featured desktop environments.

A desktop that works out of the box, while remaining entirely yours.

## Planned features

- Native Wayland compositor.
- Multiple layouts: Scrolling, Dwindle, Floating, Nerd, Monocle and Grid.
- Per-workspace layouts and dynamic layout switching.
- Simple, declarative KDL configuration.
- Live configuration reloading.
- First-run setup wizard.
- Optional status bar, dock and application launcher.
- Graphical settings application.
- Keyboard-driven workflow.
- Multi-monitor support.
- Public IPC interface and command-line utilities.
- XWayland compatibility.

## Project status

Gota is currently in early development. It is not yet ready for daily use.

The main executable can start an explicit nested Wayland session using wlroots
0.20.2 through the Go compositor core. The core tracks each xdg toplevel across
map, unmap and remap until destruction or session shutdown. Two independent
clients can render in one nested output. See the
[multiple-client verification instructions](docs/development.md#basic-window-lifecycle-phase-04). Input forwarding, focus management
and layouts remain unimplemented; this is not a daily-use desktop.

With the [native development dependencies](docs/development.md#native-prerequisites-on-fedora)
available, run inside an existing Wayland session:

```sh
make native-build
./bin/gota --help
./bin/gota --version
WLR_RENDERER=pixman ./bin/gota --nested
```

Gota announces `GOTA_WAYLAND_DISPLAY=wayland-N`. In another terminal, substitute
that child socket in a command-local override:

```sh
env WAYLAND_DISPLAY=wayland-N foot --config=/dev/null -- sh -c \
  'printf "Hello, Gota!\n"; sleep 10'
```

Stop Gota with Ctrl-C or SIGTERM. Keep the host shell's `WAYLAND_DISPLAY`
unchanged. With no arguments Gota prints help; session startup always requires
`--nested`. The dependency-free `make build` produces `bin/gota-cli`, which
supports help/version and clearly rejects native startup. It does not overwrite
the native `bin/gota`. No fake backend is used by either executable.

See the [backend decision](docs/adr/0001-wayland-backend.md),
[Go contract](docs/adr/0002-backend-interface.md) and
[development instructions](docs/development.md) for build details, regression
tests, limitations and the retained research executable.

## Philosophy

- Simple by default.
- Powerful by choice.
- Modular by design.
- Free software, forever.

## Contributing

Contributions, ideas and constructive feedback are welcome.

## License

Copyright (C) 2026 Bautista Tobal and Gota contributors.

Gota is free software licensed under the GNU General Public License, version 3 or (at your option) any later version.

SPDX-License-Identifier: GPL-3.0-or-later

See the [LICENSE](LICENSE) file for details.
