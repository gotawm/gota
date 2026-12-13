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

An isolated wlroots 0.20.2 experiment has been verified with a real native client
inside a Wayland session. See the [backend decision](docs/adr/0001-wayland-backend.md)
and [development instructions](docs/development.md). The default executable is
still the bootstrap program.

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
