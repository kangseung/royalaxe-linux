# Changelog

## 1.4.0 — desktop-style zero-argument launcher

- The main entry is now simply `royalaxe` with no subcommand: it starts the
  local dashboard, opens the browser automatically and enables the already
  validated light/screen controls. Double-clicking the Linux/Windows binary
  now lands directly in the full UI instead of printing a CLI usage screen.
- Added `royalaxe ui` as the explicit alias with `--read-only`, `--no-open`,
  `--addr` and `--screen-library`. `royalaxe ui --read-only` restores a
  read-only interface. The older `royalaxe serve` entry remains read-only by
  default for scripts and existing users.
- The desktop launcher falls back to a free loopback port when the default
  `127.0.0.1:8787` is busy, and adds a top-bar “退出客户端” button backed by
  `POST /api/quit` (POST only, same-origin, `X-Royalaxe-Quit: confirm`).
- Rewrote README onboarding around double-click → browser UI → import the
  official `.scr` via the file picker. CLI references now marked optional /
  advanced. Updated SECURITY, audit, protocol and screen docs for the new
  default; model/firmware/screen-version gates and per-action confirmations
  are unchanged.
- Added quit-endpoint tests; `go test ./...`, `go vet ./...` and JS syntax
  checks pass. Version bumped to 1.4.0 for all release builds.

## 1.3.0 — XL98 screen preset library and validated screen upload

- Added `internal/screen`: strict parser for the user-supplied official
  `PresetScrWork.scr` (56 presets / 967 frames in the XL98 v1.0.5 file),
  row-major preview frames, and the official **column-major** wire ordering.
- Added `royalaxe screen library|import|version|apply|animation`. Import
  validates first, atomically stores the file in the per-user config dir, and
  never bundles/downloads vendor assets. Applying preset frames requires
  `-confirm`; mode switching has its own `-on|-off -confirm`.
- Matched the official Windows HUB v1.0.5 HID captures byte-for-byte for the
  BK preset (4 frames / 100 blocks) and CubeyStare (27 frames / 675 blocks),
  including A9 poll, 0x29 block checksum/header fields and the frame delay.
- Added the verified `GET_SCREENVERSION 0xAD` (value 0x0107) and the
  `SET_OLEDEFFECT 0x2B` + `SET_OLEDCLOCK 0x28` “动画显示” switch (USER mode
  66 ↔ LedClock mode 64 plus local time). Positive/negative readbacks passed
  on XL98 / firmware 0x0113.
- Dashboard: dynamic canvas previews for the whole library, name filter,
  `.scr` import button, per-preset Apply, USER/clock toggle, and status text.
  Added `/api/screen/library`, `/api/screen/import`, `/api/screen/apply`,
  `/api/screen/animation`; writes stay behind allow-writes + confirm header +
  same-origin + validated model/firmware/screen-version gates.
- Real XL98 validation (Windows HID backend built from the same Go code):
  BK upload returned frames=4, blocks=100, bytes=5460, readyPolls=4, then
  `oledEffect.mode=66` USER and `errors=[]`; mode toggle returned 64 → 66.
  There is no pixel readback, so the result is handshake/wire-level, not a
  per-pixel physical-display proof. Custom canvas/text/eraser/frame-edit and
  “我的作品” UI remain unimplemented.

## 1.2.0 — read-only screen-effect discovery

- Opened the official Windows HUB v1.0.5 “屏幕” page and documented its preset
  animations, custom editor and “我的作品” gallery as an unimplemented feature
  set; no vendor assets were copied.
- Added the validated optional `GET_OLEDEFFECT 0xAB` read to `probe`.
  XL98 returned mode 66 `USER`, rawSpeed 2, value 4, option 0, RGB #000054,
  decoded as `oledEffect`; the dashboard has a read-only “屏幕效果” section.
- Added docs/SCREEN_EFFECT.md and sanitized evidence. This is only the current
  screen-effect type, not animation frame data. Screen material upload/edit
  remains untested and has no write path.

## 1.1.0 — Windows HUB parity review

- Opened the extracted official ROYALAXE HUB v1.0.5 on Windows and compared its
  XL98 lighting page, Chinese labels, ranges, and control directions.
- XL98 mode names now come from the Windows KB.ini/ven.xml mapping (mode 6 is
  繁星点点, not the macOS-derived 雨滴). Other unverified models keep fallback
  names; unknown XL98 modes show "模式 N" rather than a fabricated name.
- Brightness now accepts 0..4 as on the Windows slider: 0=关闭, then
  25/50/75/100%. Main and side 0 writes were hardware-tested and restored.
- Speed buttons now run 4→0 with 快/慢 labels, matching the observed Windows
  direction (clicking Windows 快 wrote raw 0 → decoded speed 4).
- The UI displays Windows "单色/全彩" labels from option low nibble 7/8 and
  profile numbers using the Windows 1-based presentation (raw JSON unchanged).
- Added docs/WINDOWS_PARITY_REVIEW.md. The dashboard remains a scope-limited
  diagnostic UI, not a pixel-for-pixel clone of the Windows HUB.

## 1.0.0 — delivery audit for the verified XL98 lighting scope

- Consolidated the verified read-only and optional light-control surface into
  the first 1.0 release.
- Added `docs/COMPLETION_AUDIT.md`, which maps the delivered client, hardware
  evidence, explicit exclusions, and reproducible validation steps.
- No new write field was added in this release. Physical Linux-host connection
  testing and full feature parity remain explicitly unverified.

## 0.10.0 — side-light speed validation

- Validated side-light speed as a raw byte (unlike the main light's 4-speed):
  AlwaysOn 0→3→0 and Breath 2→3, with readback and original-state restore.
- `set-speed -target side` and `/api/light/speed {"target":"side"}` now work.
  The dashboard's side-light card also shows its validated speed buttons.
- `/api/light/speed` keeps `target` optional with `main` as the default, so
  existing clients remain compatible.
- Added the side-speed evidence JSON and frame tests.

## 0.9.0 — side-light Breath validation

- Validated the side-light non-dazzle LightBreath branch on XL98 firmware
  0x0113: mode 1→2, option 8→7, RGB #FAFFFA→#0000FF, brightness 4, speed 2, then
  restored the original side-light state exactly.
- Added `royalaxe set-side-breath -color RRGGBB -confirm` and
  `/api/light/side-breath`; the side-light card's color preset now offers
  “设为呼吸” through the per-light `sideLight.breath` capability.
- This branch is deliberately limited to the validated fixed speed 2; arbitrary
  side-light speed and other side modes remain untested.

## 0.8.0 — side-light AlwaysOn color validation

- Validated the side-light non-dazzle AlwaysOn branch on XL98 firmware 0x0113:
  option 8→7, RGB #FAFFFA→#0000FF, mode 1, brightness 4, speed field 0, then
  restored the original side-light state exactly.
- Added `royalaxe set-side-solid -color RRGGBB -confirm` and
  `/api/light/side-solid`; the side-light card now has its own color input and
  “设为常亮” button when the validated capability is present.
- The UI now derives all validated control visibility from the per-light
  `writeCapabilities` list. Side-light other modes and speed remain untested.

## 0.7.0 — Breath mode validation

- Validated the official non-dazzle `LightBreath` branch on XL98 firmware 0x0113:
  mode 6→2, option 8→7, RGB #B4B4B4→#0000FF, brightness 4, speed 2, then restored
  the original Raindrop state.
- Added `royalaxe set-breath -color RRGGBB -confirm`, `/api/light/breath`, and a
  “设为呼吸” button beside the color preset in the dashboard.
- Documented a firmware quirk: switching into Breath may reuse the previous Breath
  speed instead of the speed byte in the transition frame. Cross-mode Breath
  requests therefore verify only mode/option/RGB/brightness; once in Breath,
  `set-speed` changed speed 3→2 successfully.
- One more narrow mode/color branch is validated; other modes and RGB
  combinations remain untested.

## 0.6.0 — AlwaysOn mode and color validation

- Validated the official non-dazzle `LightAlwaysOn` main-light branch on XL98
  firmware 0x0113: mode 6→1, option 8→7, RGB #B4B4B4→#0000FF, then restored
  the exact original state. Each write waited three seconds and was read back.
- Added `royalaxe set-solid -color RRGGBB -confirm`, `/api/light/solid`, and a
  color input with “设为常亮” in the dashboard. Brightness defaults to the current
  value; an optional 1..4 override is accepted.
- The Firmware retained the previous main-light speed byte in AlwaysOn mode
  (speed is not used by that mode); it is not treated as a validated field.
- One mode/color branch is validated, not the entire mode/RGB matrix.

## 0.5.0 — main-light speed validation

- Validated main-light speed on XL98 firmware 0x0113: speed 2→3→2, preserving
  mode, brightness, RGB and the side light. Each write uses the same BIT8
  layout, three-second silence, sparse readiness check and readback.
- Added `royalaxe set-speed -value 0..4 -confirm`, `/api/light/speed`, and a
  main-light speed selector in the dashboard. `mainLight.speed` is reported only
  for the validated model/firmware.
- Added the XL98 speed frame test and sanitized hardware evidence.
- Default remains read-only; writes require explicit opt-in and stay limited to
  XL98 firmware 0x0113.

## 0.4.0 — side-light brightness validation

- Validated side-light brightness through `SET_SLEDPARAM 0x08` on XL98 firmware
  0x0113: 4→3, three-second post-write silence, readback 3, restore 4, and state
  comparison against the pre-write snapshot.
- Added `-target side` to `set-brightness`; the dashboard now offers brightness
  controls on both light cards. Web requests accept `target: "main"|"side"` and
  the write capability list includes both fields.
- Side-light speed is encoded/decoded raw, unlike the main light's `4 - byte`;
  both write frame layouts and BIT8 checksums have unit tests and hardware
  evidence.
- Default mode remains read-only; both writes stay gated to XL98 firmware 0x0113
  and require explicit opt-in.

## 0.3.0 — read-only XL98 keymap

- Added an eight-page `GET_KEYMATRIX 0x89` reader. Because its 64-byte replies do
  not echo the command, every page is preceded by a GET_REV marker and accepted
  only after the reply differs from that marker.
- Added `royalaxe keymap --json`, `/api/keymap`, and a dashboard “读取键位表”
  action. The report has 128 four-byte slots, changed-slot indices, and a
  comparison against the embedded XL98 firmware 0x0113 default matrix.
- Real XL98 USB capture: all 8 pages, 512 bytes, matched the official
  `defaultMatrix_yc500_xl98_soc` byte-for-byte. No keymap write is implemented.
- Added a sanitized keymap capture, a replay test, and an API validation.

## 0.2.0 — XL98 validation and gated main-light brightness

- First real-hardware validation: ROYALAXE XL98 over USB (`0x3151:0x4015`,
  firmware `0x0113`, model ID 932). All eight GET queries returned the
  expected echo; five consecutive snapshots decoded identically.
- Fixed Windows `HidP_GetCaps` success detection (`HIDP_STATUS_SUCCESS` is
  `0x00110000`) and restricted device selection to the vendor collection
  (`0xffff:2`) only. The connected keyboard, consumer and system collections
  are no longer candidates.
- Added a sanitized real-capture fixture and replay test.
- Added `docs/HARDWARE_VALIDATION.md` with raw replies and limits.
- Wrote and read back main-light brightness 4→3→4 on XL98 firmware 0x0113
  using the official BIT8 setter layout, with a three-second no-command silence
  after each write. The entire restored snapshot matched the pre-write state.
- Added `royalaxe set-brightness -value N -confirm` and an opt-in dashboard
  control. Both refuse any model/firmware except XL98 0x0113 and never retry a
  write automatically. `serve` remains read-only unless
  `--allow-experimental-writes` is passed; the POST endpoint also requires a
  confirmation header and same-origin JSON.
- Corrected side-light speed decoding after hardware readback: the official
  side-light getter uses the raw byte, while the main-light getter uses
  `4 - byte` (the earlier shared decoder was wrong).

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
