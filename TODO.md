# TODO:

## Future ideas:

- Once the cbb season starts, check whether `list --sport cbb` needs `groups=50` sent by default (offseason, ESPN returned the same 43 games with or without it; cfb needs 80 or it only returns the top 25)
- Make it work outside Omarchy (Linux first; the OS-specific code is toast.go, visible_linux.go, cmd/playcall/resume.go and paths.go):
  - Done in 0.3.0 work: the `notify-send` fallback and focus-based routing without Hyprland. Left: Sway's own check through `swaymsg -t get_tree` (GNOME and KDE hide workspaces from Wayland clients).
- Windows, beyond what 0.6.0 does:
  - Window visibility: routing goes by focus only; a minimized or covered window check would need a Windows API.
  - Autostart: a registry Run key or a Startup-folder shortcut, in place of systemd.
- League logos: show the league's logo (NFL, NBA, MLB, ...) in the picker's sport selector and/or the game header. ESPN's scoreboard has a `leagues[].logos` entry per league; check which variants it gives (light and dark) and cache them like the team logos.
