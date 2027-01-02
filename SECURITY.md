# Security and safety notes

## Scope

This is a local hardware control client. The diagnostic `probe` command and the
legacy `serve` command are read-only by default. The normal zero-argument /
desktop launcher opens the same dashboard with the individually validated
light and screen writes **enabled by design**; `royalaxe ui --read-only`
restores a read-only interface. It sends HID Feature Reports only to a hidraw
interface whose USB/HID identity is in its small ROYALAXE allow-list and whose
report descriptor has the vendor collection usage (`0xffff:2`).

Validated writes on XL98 firmware 0x0113 are main/side-light brightness and
speed, main-light AlwaysOn/Breath color, side-light AlwaysOn/Breath color,
screen-preset uploads (screen version 0x0107), and the USER/LedClock screen
mode switch. In the normal desktop launcher these routes are enabled; every
write still needs a per-action browser confirmation, a same-origin request and
the explicit write header, and the hard model/firmware/screen-version checks
remain in force. The legacy `serve` entry stays read-only unless started with
`--allow-experimental-writes`; individual CLI write commands need `-confirm`.
Light writes and screen-mode changes wait three seconds with no commands, then
read back. A screen upload sends only the selected preset's validated frame
blocks after an A9 readiness handshake; it does not retry a failed block. Other
lighting fields, custom screen editing, firmware flashing, bootloader entry,
reset, key remapping, macros and other bulk writes are not implemented.

## Local dashboard

The zero-argument `royalaxe`, `royalaxe ui` and `royalaxe serve` launchers all
refuse a non-loopback listen address. The HTTP API has no authentication
because it is designed for the local desktop user only. Do not put a reverse
proxy, port-forwarding rule, or public tunnel in front of it. Use
`--addr 127.0.0.1:PORT` (the default); when the desktop launcher's default port
is busy it automatically falls back to another loopback port.

The page makes no third-party network requests and ships no analytics. The
server sends no CORS headers and treats device strings as untrusted text in
the Web UI. Its quit endpoint requires POST, same-origin and an
`X-Royalaxe-Quit: confirm` header; it is only available when the launcher owns
the local server.

## HID safety

The probe uses only read commands. A keyboard's configuration channel can
still be affected by firmware bugs. Light writes are single-field; screen
uploads send many frame blocks. Neither retries a failed SET; if a handshake,
transfer, or readback fails, stop and power-cycle the keyboard. Do not send
third-party SET commands while this probe is running. Close ROYALAXE HUB and
any other configuration utility before using it. Do not use the write path on
another model, firmware or screen version.

Screen uploads cannot read the current animation pixels back. Success means the
A9 readiness handshake, all frame blocks, the quiet period and a mode readback
passed; it is not a per-pixel display proof.

The dashboard's `.scr` import is not a keyboard write and is available without
allow-writes. It requires a same-origin binary POST with an
`X-Royalaxe-Import: confirm` header, parses the complete upload first, and only
then atomically replaces the configured library file. Imported files are
validated vendor-format parser input, never executable code. The HTTP API never
accepts a filesystem path from a browser.

No warranty is provided. This software is not a recovery or flashing tool.

## Reporting

Please do not publish a full USB serial number, a firmware image, or another
person's device dump in an issue. The JSON exported by this client contains
the HID interface name, model/firmware IDs, and vendor feature-report replies;
it does not include serial numbers or keypress contents.
