# playcall

Follow a live game play by play. playcall polls ESPN's free scoreboard and
play-by-play feeds and reports each play as it happens, in a small desktop
window, as a desktop notification, or as plain text on the command line.

Supported leagues: NFL, NBA, MLB, NHL, WNBA, college football (FBS) and men's
college basketball.

No API key is needed. playcall uses ESPN's public site API, which is
unofficial and undocumented, so it can change without notice.

## What you get

![The game picker on college football's Top 25, with rankings, records and kickoff times](docs/screenshots/picker-top25.png)

![A baseball game in progress with the bases loaded: the score, the bases, the count and outs, the batter and pitcher, and the newest plays, including a pitching change](docs/screenshots/game-baseball.png)

![A football game in progress: the timeouts left for each team, the ball, the down and distance, and a touchdown row updated with its extra point](docs/screenshots/game-football.png)

- **A GUI** (`playcall-gui`, built with [Fyne](https://fyne.io)): pick a game
  from today's scoreboard, then watch a header with both teams' logos, the
  score, clock and situation, over a list of plays, newest first. Urgent plays
  (scores, turnovers, penalties and so on) are highlighted in a color you
  choose. Settings cover favorite teams, a default conference per sport and
  the poll interval.
- **Possession markers** for football and basketball. ESPN does not report
  possession in basketball, so it is inferred from the plays. Baseball shows
  the bases as a diamond, the balls, strikes and outs as circles, and the
  batter and pitcher under the teams.
- **Timeouts and game context** in the header: football timeouts left as
  circles under each score, basketball timeouts with team fouls and the bonus,
  college rankings, season records for every league, and a countdown through
  the NFL and college halftime.
- **Series standings** in the title during a playoff series, such as
  `(LAD 2-1)` or `(BOS WINS)`.
- **Toasts**: when the window is not on screen (another workspace, hidden or
  covered by the settings screen), plays go to a desktop notification instead,
  with the ball for the team that has it.
- **A CLI** (`playcall`) that prints the same text, with no dependencies
  beyond the Go standard library, and can follow a game in a terminal,
  printing each play and each change of the header as a time-stamped line.

## Platform

Linux and Windows. This is what has actually been run, and what has not:

| Setup | Status |
| --- | --- |
| Omarchy (Arch, Hyprland, Wayland): GUI, toasts with click-to-open, window-or-toast routing by workspace | Used daily on live games |
| Clean Ubuntu 24.04 container, Xvfb (X11), no Hyprland: tests and both builds pass; the GUI follows a mock game; with no notification program the plays go to the window with one warning in the log; with `notify-send` and `dunst` unfocused plays toast and are also in the window; window focus decides window or toast, with and without `openbox` | Tested on 2026-10-12 (fixtures only, no live game) |
| The CLI (`list`, `teams`, `follow`, the terminal feed) | Run on both of the above, with and without `--out` |
| GNOME, KDE, Sway and other desktops, any Wayland session but Hyprland | Not tested. The focus-based routing should work, but nobody has seen it |
| Windows 11: tests pass; GUI on live games, notifications with click-to-open, window-or-notification routing by visibility (minimized, another virtual desktop, covered), icon | Tested on 2026-11-27 |
| Windows 10 | Not tested |
| macOS | Not supported, not tested |

How the pieces pick what to use on Linux (see [Windows](#windows) for the
differences there):

| Feature | Uses |
| --- | --- |
| Toasts | `omarchy-notification-send`; if it is not installed, `notify-send` (no click-to-open); if neither works, the window alone and one warning in the log |
| Window-or-toast routing | Hyprland (`hyprctl`) when it answers; otherwise a window with focus counts as visible and one without gets toasts. Windows checks the window itself (see Windows below) |
| Files | `$XDG_CONFIG_HOME` and `$XDG_CACHE_HOME` (see Files below) |
| Autostart | Not built. `playcall resume` can run from a systemd user unit that you write yourself; the CLI does not create one |

The OS-specific code is kept in its own files behind small interfaces so that
other platforms can be added later.

## Install

There is no package or download yet: you build it from source. You need Go 1.24
or newer. These steps are for Linux; [Windows](#windows) has its own. The GUI
also needs cgo and Fyne's system libraries (a C compiler plus OpenGL and
windowing headers; see
[Fyne's prerequisites](https://docs.fyne.io/started/)). On Debian or Ubuntu
that is `gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
wayland-protocols`; the Wayland headers are needed to build even on X11,
because GLFW compiles both backends. (These were checked on Ubuntu 24.04 with
Go 1.24.)

```sh
git clone https://github.com/mjgreenjr/playcall-gui.git
cd playcall-gui
make install            # builds both programs and copies them to ~/.local/bin
```

`make install` puts `playcall` (the CLI) and `playcall-gui` in
`$(PREFIX)/bin`, which is `~/.local/bin` unless you give another prefix
(`make install PREFIX=/usr/local`, with `sudo` if that folder needs it). Make
sure that folder is on your `PATH`. `make uninstall` removes them again.

Other targets: `make` or `make build` builds in the repo folder without
installing, `make cli` / `make install-cli` do the command-line program only
(it needs nothing but Go, so it works where the GUI's libraries are missing),
and `make test` runs `go vet` and the tests. Without `make`:

```sh
go build -o playcall ./cmd/playcall          # CLI, static, stdlib only
go build -o playcall-gui ./cmd/playcall-gui  # GUI, needs cgo
```

The GUI does not add itself to a launcher: start it from a terminal, or point a
launcher entry or key binding at `playcall-gui`.

## Windows

You need Go, Git and, for the GUI, a MinGW-w64 gcc (Fyne needs cgo), which also
provides `windres`. With winget:

```powershell
winget install GoLang.Go
winget install Git.Git
winget install BrechtSanders.WinLibs.POSIX.UCRT
```

Open a new terminal afterwards so the new `PATH` applies. Then, in PowerShell:

```powershell
git clone https://github.com/mjgreenjr/playcall-gui.git
cd playcall-gui
go build -o playcall.exe ./cmd/playcall
windres -O coff -I cmd/playcall-gui/icon -i cmd/playcall-gui/icon/icon.rc -o cmd/playcall-gui/rsrc_windows_amd64.syso
$env:CGO_ENABLED='1'
go build -trimpath -ldflags "-H=windowsgui" -o playcall-gui.exe ./cmd/playcall-gui
```

The first GUI build takes several minutes. The `windres` line adds the icon and
can be skipped. If the GUI build fails with "build constraints exclude all Go
files" in `go-gl`, gcc is not on `PATH`. There is no installer: run the `.exe`
files from wherever you keep them.

`.\playcall.exe test-notify` shows a sample notification.

What differs from Linux:

- Notifications are shown through PowerShell under the name "playcall", which
  is registered for your user account the first time. They are silent, and a
  click opens the game's ESPN page. If they cannot be shown, the plays stay in
  the window and the log says why.
- Windows shows one notification at a time, so the GUI combines each poll's
  routine plays into one; hover over it to see them all. Scoring plays,
  turnovers and other urgent plays, and the end of the game, are sent at once.
  The CLI sends one notification per play.
- The GUI sends plays to its window while at least half of the window shows,
  and to notifications when it is minimized, on another virtual desktop, or
  more than half covered by other windows or off the screen. Focus does not
  matter. A screen counts even when nobody is looking at it: a window on a
  virtual display that a remote-desktop program (RustDesk, for one) adds, but
  that you are not viewing, still gets the plays.
- `--dry-run` prints `Exec: xdg-open ...` on Windows too. That is the Linux
  click command, kept so the output is the same everywhere; a real Windows
  notification opens the page itself.
- Files are under `%AppData%\playcall` (`config.json`) and
  `%LocalAppData%\playcall` (state, caches and `playcall.log`), in place of the
  folders listed under [Files](#files).

## Use

### GUI

```sh
./playcall-gui                        # game picker
./playcall-gui --sport nhl            # picker, starting on NHL
./playcall-gui --sport nba --game ID  # follow one game directly
./playcall-gui --resume               # follow the game watched last
```

`--mock fixture.json` replays a saved feed as if it were live (`--step` sets
how many plays appear per poll), which is handy for trying things out
without a game on:

```sh
./playcall-gui --sport nhl --mock test/fixtures/playbyplay_nhl_multi_plays.json
```

### CLI

```sh
./playcall list --sport mlb               # today's games (favorites only unless --all)
./playcall list --sport cfb --group "Big Ten"
./playcall teams --sport nfl
./playcall addfavorite BUF --sport nfl
./playcall follow BUF --sport nfl --dry-run --once   # print, don't notify
./playcall follow BUF --sport nfl                    # keep following in this terminal
./playcall follow BUF --sport nfl --out buf.txt      # same, appended to a file (tail -f it)
```

`follow` takes a game id or a team abbreviation. `--dry-run` prints to stdout
instead of sending toasts, and `--once` does a single poll and exits; together
they never touch your state file or the systemd unit.

Without `--once`, `follow` keeps going until the game ends (or Ctrl-C) and
prints one line per play and one per change of the header (score, clock, down
and distance, timeouts, series), each with a time stamp, to stdout or, with
`--out FILE`, appended to that file (made if it is missing, never emptied).
It sends no toasts and writes no state file, and the log stays in
`playcall.log`, so the output is only the game:

```
21:40:54 HEADER BAL 21 (4-1) @ ATL 23 (2-3) · 0:40 4th · 1st & 10 at ATL 25 · Timeouts BAL 1, ATL 0
21:40:54 PLAY   BAL 21 · 0:40 4th · ATL 23 | T.Huntley pass short right to M.Andrews ...
```

### Files

Under `$XDG_CONFIG_HOME` and `$XDG_CACHE_HOME` when those are set (`~/.config` and `~/.cache` otherwise). If you set them but already have the old `~/.config/playcall` or `~/.cache/playcall`, those keep being used until the new folders exist.

| Path | Contents |
| --- | --- |
| `~/.config/playcall/config.json` | favorite teams per sport, poll interval (default 10 s, minimum 5 s), GUI settings |
| `~/.cache/playcall/state.json` | the game being followed (CLI) |
| `~/.cache/playcall/logos/` | team logos, downloaded once and cached |
| `~/.cache/playcall/first_half.json` | a college football game's first-half timeout totals, so a restart in the second half keeps the circles (kept a week) |
| `~/.cache/playcall/standings/` | each pro league's division records, refreshed when a followed game ends |
| `~/.cache/playcall/playcall.log` | log |

## Layout

```
cmd/playcall        CLI: flag parsing and printing only
cmd/playcall-gui    Fyne GUI (the only place Fyne is imported)
internal/espn       HTTP client and JSON types for ESPN's endpoints
internal/core       per-sport rules, poll loop, state, config, sinks
internal/sports     sport and league tables
test/               fixtures and golden transcripts
```

The core never prints or exits. It turns plays into `Event` values and hands
them to a `Sink` (stdout, toast or window), so every output shows the same
text.

## Develop

```sh
.claude/hooks/verify.sh < /dev/null   # gofmt, go vet, go build, go test
```

On Windows run it in Git Bash, with `jq` installed
(`winget install jqlang.jq`). The `windows` GitHub Actions workflow, started by
hand, builds and tests on Windows.

Tests need neither the network nor a notification daemon. Golden files in
`test/golden/` pin the exact output for every fixture; see `.claude/skills/golden-tests/SKILL.md` for the rules around them and
`.claude/skills/message-contract/SKILL.md` and `sport-rules/SKILL.md` for the message contract per sport.

## Known limits

**Plays arrive late.** ESPN posts a play 40 to 80 seconds after the time it
stamps on it (measured over several football games; overtime plays in a college
game came 45 to 60 seconds after), and playcall then adds up to one poll
interval (10 seconds by default). A play can show up a minute or more after it
happened, so it may trail a live broadcast by about as much, and a stream with
its own delay can be ahead or behind it either way.

**College football timeout circles can be missing.** ESPN reports one number
per team, the timeouts charged over the whole game. It never resets at the
half or in overtime, and it is blank once the game ends, so playcall can only
work out what is left in the current half or overtime period by remembering
the count from the start of that period. The plays cannot stand in for it:
ESPN files official (TV, injury and two-minute) stoppages under a team, just
like a timeout the team called, so counting timeout plays gets the number wrong
about one time in ten. The result:

- If you start the app in the second half, after missing the first half's
  total, the circles stay off for that game. They also come back if no team
  has used a timeout yet. The app saves the first half's totals, so
  restarting it later in the same game keeps the circles.
- If you start or restart the app in the middle of an overtime period, the
  circles stay off for that period and return with the next one. Each team
  gets one timeout per overtime period.
- The NFL does not have this problem: its counter restarts each half and each
  overtime, so the circles are right whenever you start the app.

## What's next

See the [roadmap](ROADMAP.md): a waybar module, then golf and tennis, then a
compact window, the CFL and soccer, and further out rugby, Australian rules,
cricket, motor racing and following several games at once.

## Credits and data

Game data and logos come from ESPN and belong to ESPN and the leagues and
teams. This project is not affiliated with or endorsed by ESPN, The Walt
Disney Company or any league or team.

playcall reads ESPN's unofficial, undocumented site API, which ESPN has not
licensed for this use. It is meant for personal, non-commercial use, and it
asks ESPN for data no more often than the polling interval you set. ESPN's
terms of use (Disney's general terms) restrict automated access to its
services, so you are responsible for making sure your own use complies with
them. ESPN may change or block the API at any time. The test fixtures are
snapshots of ESPN responses, kept only for regression testing.

## License

[MIT](LICENSE). The license covers this code only, not ESPN's data or logos.
