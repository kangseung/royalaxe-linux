# Changelog

## Unreleased

- First real-hardware validation: ROYALAXE XL98 over USB (`0x3151:0x4015`,
  firmware `0x0113`, model ID 932). All eight GET queries returned the
  expected echo; five consecutive snapshots decoded identically.
- Fixed Windows `HidP_GetCaps` success detection (`HIDP_STATUS_SUCCESS` is
  `0x00110000`) and restricted device selection to the vendor collection
  (`0xffff:2`) only. The connected keyboard, consumer and system collections
  are no longer candidates.
- Added a sanitized real-capture fixture and replay test.
- Added `docs/HARDWARE_VALIDATION.md` with raw replies and limits.

## 0.1.1 — release packaging

- GitHub release tarballs now include the linked `docs/`, `SECURITY.md` and
  `CHANGELOG.md`, so paths in the packaged README resolve offline.
- The release workflow also builds and publishes the optional Windows
  read-only probe and its SHA-256 file.
- No keyboard protocol or query behaviour changed from 0.1.0.

## 0.1.0 — read-only preview

- Go single-binary Linux backend (amd64, arm64; CGO disabled).
- Linux hidraw feature-report transport using `HIDIOCGFEATURE` /
  `HIDIOCSFEATURE`, with report descriptor check for Usage Page `0xffff`,
  Usage `2`.
- Eight GET-only queries: model ID, firmware, battery, profile, report rate,
  keyboard options, main lighting, side lighting.
- Echo validation with stale-report retry; JSON diagnostics; no SET commands.
- Embedded local dashboard on loopback, with JSON export.
- udev rules, CI, tag-triggered prerelease workflow and documentation.
- Device predictions come from the official front end's ROYALAXE table;
  E75 / XL98 and all other entries still need real-hardware validation.
- Optional Windows read-only validation probe using SetupAPI/HidD_*; it uses
  the same GET-only protocol and is not part of the Linux release archive.
- Node identities in the dashboard are now opaque device paths, so the same
  local API works for Linux `/dev/hidrawN` and Windows HID interface paths.
- `devices --all-hid` (text or JSON) lists every enumerated HID interface with
  VID/PID, Usage Page/Usage and access state without sending any HID query;
  an empty candidate list is now encoded as `[]` rather than `null`.
