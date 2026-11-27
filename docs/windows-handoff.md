# Windows port: handoff

State as of 2026-11-27, for work continuing on a Windows machine. `CLAUDE.md`
and the skills hold the project's rules; this file holds what they do not.
Keep it current, and delete it once Windows is supported.

## Where things stand

| Piece | Commit | State |
|---|---|---|
| Build workflow (`.github/workflows/windows.yml`, run by hand) and `visible_windows.go` | `56aa2dd` | One run succeeded (both programs built). The GUI starts on Windows and a live college basketball game page looked right. |
| App icon (`cmd/playcall-gui/icon/`, `GLFW_ICON` resource) | `7ef51b2` | Never built for Windows. The workflow's `windres` step has not run. |
| Notifications (`internal/core/wintoast.go`, `notify_windows.go`) | `d3ca6d1` | Compiles and passes `go vet` when cross-compiled. The PowerShell script has never run. |

The released version is 0.5.2, which is Linux only. `CHANGELOG.md` has an
"Unreleased" entry for the icon.

## To check on Windows

Notifications:

- [ ] The real script runs: `$env:PLAYCALL_TRY_TOAST='1'; go test ./internal/core -run WindowsToast -v`
- [ ] `.\playcall.exe test-notify` shows a "Test" notification from "playcall" (a failure is logged only at DEBUG, in `%LocalAppData%\playcall\playcall.log`).
- [ ] Clicking it opens a browser. The test event's game number is made up.
- [ ] Following a live game with another window focused: notifications arrive, no console window flashes, and the delay is acceptable (each one starts PowerShell).
- [ ] With the game window focused, plays stay in the window.

The script registers `HKCU\Software\Classes\AppUserModelId\playcall`. Keep
ESPN's text out of the script itself (see the `toasts-and-routing` skill).

Icon: title bar, taskbar and File Explorer, at the machine's display scaling.

## Setting up

- Go (`winget install GoLang.Go`) and Git for Windows, whose Git Bash runs the hooks.
- A MinGW-w64 gcc on `PATH` for the GUI (Fyne needs cgo). It brings `windres`.
- `jq`, which both hooks in `.claude/hooks/` call.

Build, from the repo root in PowerShell:

```powershell
go build -o playcall.exe ./cmd/playcall
windres -O coff -I cmd/playcall-gui/icon -i cmd/playcall-gui/icon/icon.rc -o cmd/playcall-gui/rsrc_windows_amd64.syso
$env:CGO_ENABLED='1'
go build -trimpath -ldflags "-H=windowsgui" -o playcall-gui.exe ./cmd/playcall-gui
```

## Known obstacles

The tests have never run on Windows. Expect the verification hook to fail until
this is sorted:

- `cmd/playcall-gui/router_test.go` has `TestHyprVisible`, which uses Linux-only
  code (`hyprVisible`, `hyprOutput`), so the GUI's tests will not compile. Move
  that test to a `visible_linux_test.go`.
- Other tests may assume Linux paths or programs. A golden difference is a bug
  in the code, never a reason to edit a golden.
- The Stop hook has a 120 second timeout (`.claude/settings.json`), which a
  first Fyne build can exceed. Run `/verify` or a build once beforehand.

## After that

1. Run all the tests in the Windows workflow.
2. Update the README (it says Linux only), `CLAUDE.md`, `TODO.md` and `ROADMAP.md`.
3. Add the changelog entry for Windows. This is a minor release (0.6.0).

## Working rules

- Commit on `master` with the GitHub noreply address already used in the history.
- Run `/verify` before committing. Push only when asked.
- Do not bump the version, tag or release unless asked.
- Pull before starting, and push before moving back to the other machine.
- The Linux machine must still pass: check there after changing shared code.
