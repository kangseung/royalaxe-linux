# Contributing

The default path is read-only. Validated writes are XL98 firmware 0x0113
main/side-light brightness, main-light speed, main-light AlwaysOn/Breath color and
side-light AlwaysOn/Breath color. Keep them conservative and opt-in.

1. Run `go test ./...` and `go vet ./...` before opening a pull request.
2. Do not add a SET / reset / bootloader / firmware command unless it has
   physical-hardware before/after evidence, a narrow capability gate, a
   conservative post-write silence and readback, and no automatic retry.
   Multi-page or bulk writes remain out of scope for now.
3. Do not commit vendor installers, decompiled source, vendor artwork, fonts or
   firmware. Protocol facts and independently written code are welcome.
4. For a hardware report, include the model ID, connection type, Linux kernel
   version, and redacted JSON from `devices --json` and `probe --json`.
5. Keep new claims tied to evidence: say whether a result came from a unit test,
   a simulated transport, or a real keyboard.

New model IDs can be added to `internal/devices/models.json` only with a
source/reference for the identity; do not infer a model from a shared PID.
