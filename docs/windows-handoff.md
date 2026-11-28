# Windows port: handoff

State as of 2026-11-27, for work continuing on a Windows machine. `CLAUDE.md`
and the skills hold the project's rules; this file holds what they do not.
Keep it current, and delete it once Windows is supported.

## Where things stand

| Piece | Commit | State |
|---|---|---|
| Build workflow (`.github/workflows/windows.yml`, run by hand) and `visible_windows.go` | `56aa2dd` | One run succeeded (both programs built). The GUI starts on Windows and a live college basketball game page looked right. |
| App icon (`cmd/playcall-gui/icon/`, `GLFW_ICON` resource) | `7ef51b2` | Built locally with WinLibs `windres`; shows in the title bar, taskbar and File Explorer. The workflow's `windres` step has still not run. |
| Notifications (`internal/core/wintoast.go`, `notify_windows.go`) | `d3ca6d1` | The script runs (about 0.8 s per notification), shows under "playcall", and a click opens the browser. On a live game: no console flash; bursts trailed the window, which the combining below should fix. |
| Tests | `a4d1273` | `go test ./...` and the verify hook pass on Windows, goldens included. |

The released version is 0.5.2, which is Linux only. `CHANGELOG.md` has an
"Unreleased" entry for the icon.

## To check on Windows

Notifications:

- [x] The real script runs: `$env:PLAYCALL_TRY_TOAST='1'; go test ./internal/core -run WindowsToast -v`
- [x] `.\playcall.exe test-notify` shows a "Test" notification from "playcall" (a failure is logged only at DEBUG, in `%LocalAppData%\playcall\playcall.log`).
- [x] Clicking it opens a browser. The test event's game number is made up.
- [x] Following a live game with another window focused: notifications arrive, no console window flashes, and with combined notifications they keep up with the window (a burst of 9 substitutions came as one, not a 45 second queue).
- [x] With the game window focused, plays stay in the window.

The script registers `HKCU\Software\Classes\AppUserModelId\playcall`. Keep
ESPN's text out of the script itself (see the `toasts-and-routing` skill).

- [x] Icon: title bar, taskbar and File Explorer, at the machine's display scaling.

Open questions found on Windows:

- Fixed: `test-notify` now logs a failed script at ERROR (it still exits 0).
  `TestTestNotifyNothingInstalledIsAnError` in `toast_other_test.go` covers
  the Linux side and has not run on Linux yet.
- Left as is: `--dry-run` (including `test-notify --dry-run`) prints
  `Exec: xdg-open ...` on Windows too, since that output matches the goldens
  byte for byte. The README's Windows section should say that `--dry-run`
  shows the Linux click command and that a Windows notification opens the
  page itself.
- Windows shows one notification banner at a time (any app), so bursts of
  plays trailed the window. The GUI on Windows now combines each poll's
  routine plays into one notification (`core.ToastBatch`; see the
  `toasts-and-routing` skill). Checked on a live game. List it in the
  Windows changelog entry.
- Routing on Windows goes by focus only (`visible_windows.go` is a stub): a
  game window that is on screen but not focused still gets notifications.

## Setting up

- Go (`winget install GoLang.Go`) and Git for Windows, whose Git Bash runs the hooks.
- A MinGW-w64 gcc on `PATH` for the GUI (Fyne needs cgo). It brings `windres`.
  `winget install BrechtSanders.WinLibs.POSIX.UCRT` works.
- `jq`, which both hooks in `.claude/hooks/` call: `winget install jqlang.jq`.
- winget adds both to the user `PATH`; restart Claude Code (and terminals)
  afterwards, or the hooks will not find them. Without gcc on `PATH` Go quietly
  turns cgo off, and the GUI fails with "build constraints exclude all Go files"
  in `go-gl`.

Build, from the repo root in PowerShell:

```powershell
go build -o playcall.exe ./cmd/playcall
windres -O coff -I cmd/playcall-gui/icon -i cmd/playcall-gui/icon/icon.rc -o cmd/playcall-gui/rsrc_windows_amd64.syso
$env:CGO_ENABLED='1'
go build -trimpath -ldflags "-H=windowsgui" -o playcall-gui.exe ./cmd/playcall-gui
```

## Known obstacles

- On Windows `os.UserConfigDir` reads `%AppData%` and ignores `HOME` and the
  XDG variables. A test that saves config must use `useHome` (which also sets
  `USERPROFILE`, `APPDATA` and `LOCALAPPDATA`, and stops if the config would
  land outside the test's home); before `a4d1273` the GUI shell tests wrote the
  real `%AppData%\playcall\config.json`.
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
