# Security and safety notes

## Scope

This is a local, read-only hardware diagnostic client. It sends HID Feature
Reports only to a hidraw interface whose USB/HID identity is in its small
ROYALAXE allow-list. It does not implement firmware flashing, bootloader
entry, reset, key remapping, macros, RGB writes, or raw write commands.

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
still be affected by firmware bugs; if a query looks stuck, stop the program
and power-cycle the keyboard. Do not send third-party SET commands while this
probe is running. Close ROYALAXE HUB and any other configuration utility
before using it.

No warranty is provided. This software is not a recovery or flashing tool.

## Reporting

Please do not publish a full USB serial number, a firmware image, or another
person's device dump in an issue. The JSON exported by this client contains
the HID interface name, model/firmware IDs, and vendor feature-report replies;
it does not include serial numbers or keypress contents.
