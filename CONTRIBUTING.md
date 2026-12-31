# Contributing

This project is at the **read-only hardware validation** stage.

1. Run `go test ./...` and `go vet ./...` before opening a pull request.
2. Do not add a SET / reset / bootloader / firmware write command until the read
   protocol has been validated on physical hardware and the pull request
   documents how write-after-idle timing and recovery were tested.
3. Do not commit vendor installers, decompiled source, vendor artwork, fonts or
   firmware. Protocol facts and independently written code are welcome.
4. For a hardware report, include the model ID, connection type, Linux kernel
   version, and redacted JSON from `devices --json` and `probe --json`.
5. Keep new claims tied to evidence: say whether a result came from a unit test,
   a simulated transport, or a real keyboard.

New model IDs can be added to `internal/devices/models.json` only with a
source/reference for the identity; do not infer a model from a shared PID.
