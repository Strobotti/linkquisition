#!/bin/bash
# Regenerates the xdg-activation-v1 client protocol files from the copy of the
# protocol vendored with GLFW. Requires wayland-scanner (libwayland-bin).
#
# The interface symbols get a defensive lq_ prefix, like GLFW's _glfw_ prefix for
# its own private copy of this protocol: the binary must never end up with two
# definitions of xdg_activation_v1_interface.

set -euo pipefail

cd "$(dirname "$0")"

XML="../../vendor/github.com/go-gl/glfw/v3.4/glfw/glfw/deps/wayland/xdg-activation-v1.xml"
RENAME='s/\b(xdg_activation_v1_interface|xdg_activation_token_v1_interface)\b/lq_\1/g'

wayland-scanner client-header "$XML" xdg_activation_v1_protocol.h
wayland-scanner private-code "$XML" xdg_activation_v1_protocol.c
sed -E -i "$RENAME" xdg_activation_v1_protocol.h xdg_activation_v1_protocol.c
{ printf '//go:build linux && cgo\n\n'; cat xdg_activation_v1_protocol.c; } > xdg_activation_v1_protocol.c.tmp
mv xdg_activation_v1_protocol.c.tmp xdg_activation_v1_protocol.c
