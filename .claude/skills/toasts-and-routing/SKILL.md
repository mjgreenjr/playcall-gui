---
name: toasts-and-routing
description: The toast contract (omarchy-notification-send) and the adaptive routing between the GUI window and system toasts via Hyprland. Use before changing toasts, window visibility detection or notifier code.
---

## Toast contract (ToastSink, Linux, optional)
- Use `omarchy-notification-send`. `notify-send` is only the fallback `ToastSink` runs when `omarchy-notification-send` is not installed (`exec.ErrNotFound`; no `--exec`, so no click-to-open); when neither works `Send` returns `ErrNoNotifier`, which the GUI router treats as "no toasts here" (the play goes to the window, with one WARN in the log; Fyne's own `SendNotification` was tried and dropped: its success path was never tested, and without a daemon it added about two log lines per play). Any other failure of `omarchy-notification-send` is still returned and retried.
- `--exec` must be LAST, with the command as separate words (not a quoted string).
- Example: `omarchy-notification-send -u low -t 15000 "Bills 17, Jets 14" "Mahomes 45yd TD" --exec xdg-open https://www.espn.com/nfl/game/_/gameId/401872925`
- Urgency flag: `-u normal` or `-u low` from `Event.Urgent`. Duration `-t 15000` (`NOTIF_EXPIRE_MS`). Always include `--exec xdg-open <game page url>`.
- If the command fails, `Send` returns an error so the play is retried.
- `--test-notify` sends one sample toast (title "Test", body "playcall is working") and exits.

## Windows (WindowsToastSink)
- `core.NewToastSink` picks the sink for the system: `ToastSink` everywhere but Windows, `WindowsToastSink` there (`internal/core/wintoast.go`, built and tested on every system).
- It runs `powershell.exe -NoProfile -NonInteractive -Command <script>`, with no console window. The script is fixed and the notification's XML is the one variable part, in base64. Never put ESPN's text into the script itself. This is why Fyne's `SendNotification` is not used: its Windows version writes the title and text into a PowerShell script with Go quoting.
- The script registers the app id `playcall` under `HKCU:\Software\Classes\AppUserModelId` if it is missing.
- Notifications are silent whatever the urgency. Clicking one opens the game page (`activationType="protocol"`, `https://` addresses only).
- Any failure wraps `ErrNoNotifier`: the play goes to the window, with one WARN in the log.
- Verified on Windows 11: notifications appear, a click opens the page, no console window flashes, and each one takes about 0.8 s (one PowerShell per notification).
- Windows shows one banner at a time, for every app (tested with playcall's id and PowerShell's): later ones wait until the current one closes (about 5 s, or when dismissed), so a burst of plays trailed the window by many seconds. The GUI on Windows therefore wraps the sink in `core.ToastBatch` (`cmd/playcall-gui/toast_windows.go`): urgent and `Ending` events go at once, the rest of a poll is held until `EndPoll` (`core.PollEnder`, which the poller calls after a poll's plays and before the final event, and the router passes on) and sent as one notification (`CombineToasts`: the newest play's title, then "N plays" and each play, newest first). Held plays reach the window at once. The banner shows the count line and about three plays; hovering over it expands it to all of them. Linux and the CLI still send one toast per play.

### Adaptive routing: UI vs toast (planned)
- When the Fyne GUI is running, each play event goes to the in-app UI if our window is visible, otherwise to `ToastSink` (system toast). Never both.
- Wayland does not tell clients which workspace they are on and Fyne has no workspace-visibility API, so detect visibility through Hyprland at event time (polling per play is cheap; do not use the Hyprland event socket):
  1. `hyprctl clients -j`: find our window by PID (`os.Getpid()` matches the client's `pid`; more robust than class/title), read `workspace.id`, `mapped`, `hidden`.
  2. `hyprctl monitors -j`: collect every monitor's `activeWorkspace.id` (each monitor has its own active workspace).
  3. Visible = our workspace id is in the active set AND `mapped` AND NOT `hidden`. A `special:` (scratchpad) workspace counts as hidden.
- Fallback: if `hyprctl` is unavailable or fails, a window with focus counts as visible and one without does not (`focusTracker`, from Fyne's foreground events; it starts unfocused). Sway and others could get their own check later. Keep this behind the OS-specific notifier interface with the rest of the Linux notification code.
- Windows (`visible_windows.go`, Win32 through `syscall`, standard library only): find our window by PID and GLFW's class `GLFW30`. Hidden when not shown (`IsWindowVisible`), minimized (`IsIconic`) or cloaked (`DWMWA_CLOAKED`: the windows of other virtual desktops). Otherwise walk up the z-order (`GW_HWNDPREV`) and subtract every window above that is shown, not minimized or cloaked and not click-through (`WS_EX_TRANSPARENT`, e.g. driver overlays) from our window's on-monitor area (DWM frame bounds, `EnumDisplayMonitors`); seen when at least `minShown` (half) is left. The rectangle arithmetic is in `visible_area.go`, tested everywhere; `TestDesktopVisibleReal` shows real windows and runs only with `PLAYCALL_TRY_WINDOWS=1`. Any failure falls back to focus. Each check is logged at DEBUG ("Window visibility", with why). Verified on Windows 11 with a live game: in front, a little and mostly covered, minimized, and Task View open (it cloaks the windows while it shows). A real switch to another virtual desktop is not verified yet. Windows cannot tell which screens anyone watches: a window on a virtual display that RustDesk adds but the user is not viewing counts as seen.
