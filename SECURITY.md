# Security and safety notes

## Scope

This is a local hardware diagnostic client whose **default mode is read-only**.
It sends HID Feature Reports only to a hidraw interface whose USB/HID identity
is in its small ROYALAXE allow-list and whose report descriptor has the vendor
collection usage (`0xffff:2`).

Validated writes on XL98 firmware 0x0113 are main/side-light brightness,
main-light speed, main-light AlwaysOn/Breath color and side-light
AlwaysOn/Breath color. All are
closed by default and require either a confirmed CLI command or a dashboard started with
`--allow-experimental-writes` plus the explicit write header. Each waits three
seconds with no commands, then reads back. Other lighting fields, firmware
flashing, bootloader entry, reset, key remapping, macros, screen content and
bulk writes are not implemented.

## Local dashboard

`royalaxe serve` refuses a non-loopback listen address. The HTTP API has no
authentication because it is designed for the local desktop user only. Do not
put a reverse proxy, port-forwarding rule, or public tunnel in front of it.
Use `--addr 127.0.0.1:PORT` (the default).

The page makes no third-party network requests and ships no analytics. The
server sends no CORS headers and treats device strings as untrusted text in
the Web UI.

## HID safety

The probe uses only read commands. A keyboard's configuration channel can
still be affected by firmware bugs. The validated write is single-field and
never retried; if the readback fails, stop and power-cycle the keyboard. Do
not send third-party SET commands while this probe is running. Close ROYALAXE
HUB and any other configuration utility before using it. Do not use the
write path on another model or firmware.

No warranty is provided. This software is not a recovery or flashing tool.

## Reporting

Please do not publish a full USB serial number, a firmware image, or another
person's device dump in an issue. The JSON exported by this client contains
the HID interface name, model/firmware IDs, and vendor feature-report replies;
it does not include serial numbers or keypress contents.
