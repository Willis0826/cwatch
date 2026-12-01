![cwatch: Keep an eye on your Claudes.](docs/images/banner.png)

**See all your Claude Code sessions in one place.**

`cwatch` is a dashboard and a menu bar item for macOS and iTerm2. It shows each Claude Code session in your windows, tabs, and split panes. You can see at a glance which sessions need you, which work, and which are idle. Push `Enter` in the dashboard, or click a session in the menu bar, to go to the pane of that session.

![The cwatch dashboard](docs/images/dashboard.png)

- 🟡 **permission**: Claude waits for you to approve a tool.
- 🟢 **working**: Claude works on your prompt.
- 🔵 **running**: Claude finished the turn, but background subagents, shells, or monitors still run.
- ⚪ **idle**: Claude finished and waits for your next prompt.
- 🔴 **error**: the turn stopped because of an API error.

The table also shows the project, the git branch, the current tool or the latest message, and the context size in tokens. Push `→` to see the details of a session:

![The details view](docs/images/details.png)

Push `s` to get a summary of your work of yesterday, last week, or this week. See [Summary of your work](#summary-of-your-work).

cwatch also shows an owl and the counts in the macOS menu bar. You can see them when the dashboard is closed. Click the owl to see your sessions. See [Menu bar](#menu-bar).

cwatch runs only on your computer. It makes no model calls and uses no network, except `cwatch summary` and `cwatch upgrade`. Its data stays in `~/.cwatch`.

## Install

You need macOS, iTerm2, and Claude Code.

1. Download and install the program. Use `arm64` for Apple silicon and `amd64` for an Intel Mac:

   ```sh
   curl -fsSLO https://github.com/Willis0826/cwatch/releases/latest/download/cwatch-darwin-arm64.tar.gz
   tar -xzf cwatch-darwin-arm64.tar.gz
   sudo install -m 755 cwatch /usr/local/bin/cwatch
   ```

2. Look at the change to your Claude Code settings and the menu bar agent, then install them:

   ```sh
   cwatch setup --dry-run
   cwatch setup
   cwatch doctor
   ```

   Setup also starts the menu bar item. It shows an owl with closed eyes until a session works.

3. Restart the Claude Code sessions that already run, then submit a prompt in each.

4. Open the dashboard:

   ```sh
   cwatch
   ```

   | Key | Function |
   |---|---|
   | `↑` `↓` | Select a session. |
   | `Enter` | Go to the pane of the session. |
   | `→` / `←` | Open or close the details. |
   | `/` | Filter. |
   | `s` | Summarise your work of yesterday, last week, or this week. |
   | `q` | Quit. |

The first time that you push `Enter`, macOS can ask for permission to control iTerm2. Allow it.

Do not move the program after setup. The hooks contain its path. If you move it, run `cwatch setup` again.

If you download the archive with a web browser, macOS can block the program. To unblock it, run `xattr -d com.apple.quarantine cwatch` before the `install` command.

### Install from source

If you have Go 1.26 or later (`brew install go`), run this command in the project directory instead of steps 1 and 2:

```sh
make setup
```

This command builds and installs `cwatch`, shows the change to your settings, asks you to confirm, adds the hooks and the menu bar, and runs `cwatch doctor`.

## Menu bar

`cwatch setup` also installs a menu bar item. It starts immediately and at each login. You do not need to install another app.

<img src="docs/images/menubar.png" alt="The cwatch menu bar panel" width="360">

- The menu bar shows a pixel owl, then a coloured dot and a number for each state, for example `🦉 ●1 ●2 ●1`.
- The owl shows how your sessions are:
  - Closed eyes: no session works.
  - Open eyes: a session works or needs you.
  - Yellow owl: a session needs you, and you did not see it yet. The owl becomes white again when you open the panel, or when the session changes state again.
- Click the owl to open the panel. The panel shows:
  - A chip with the number of sessions in each state, and a bar that shows the share of each state.
  - One card for each session, with the project, the git branch, the current tool, and the time since the last event. A card that needs you has a tint of its state colour.
- Click a card to go to the pane of the session.
- Click **Open the dashboard** to open `cwatch` in a new iTerm2 window.
- Click **Quit** to stop the menu bar until the next login. To start it again before that, run `cwatch setup`.
- Click outside the panel, or click the owl again, to close the panel.

The panel shows no message excerpts, because other people can see your screen.

### Alerts

When a session needs you, the menu bar shows a card in the top-right corner of the screen:

```text
┌──────────────────────────────────────────┐
▌ 🟡 api-server · fix/auth-timeout          │
▌ Waits for permission: Bash                │
▌                     [Dismiss] [Go to pane]│
└──────────────────────────────────────────┘
```

- The card shows when a session waits for permission, stops because of an API error, or finishes its turn.
- A permission card and an error card stay until you act. A card for a finished turn closes after 8 seconds.
- Click **Go to pane**, or click the card, to go to the pane of the session.
- Click **Dismiss** to close the card.
- The card does not take the keyboard focus from your pane.
- When you look at the pane of the session in iTerm2, cwatch shows no card.
- If you do not act, the owl in the menu bar becomes yellow. It becomes white again when you open the panel, or when the session changes state again.

Like the panel, the card shows no message excerpts.

If you do not want the menu bar, install with `cwatch setup --no-menubar`. To remove a menu bar that is already installed, run these commands. The first command also removes the hooks, and the second command adds them again:

```sh
cwatch uninstall
cwatch setup --no-menubar
```

The menu bar is a LaunchAgent in `~/Library/LaunchAgents/io.github.willis0826.cwatch.menubar.plist`. It writes errors to `~/.cwatch/menubar.log`.

## Summary of your work

cwatch can write a bullet list of your work from your Claude Code sessions:

```sh
cwatch summary yesterday
cwatch summary week
cwatch summary this-week
```

- `yesterday` is the previous calendar day. `week` is the previous week, from Monday to Sunday. `this-week` is the current week, from Monday until now.
- The summary has two sections: **Done** for finished work, and **Open** for work that was not finished at the end of the range.
- cwatch reads your transcripts in `~/.claude/projects` and the git commits of your projects. Then it sends a short digest to Claude with `claude -p`. The call uses your Claude Code login.
- cwatch keeps each result in `~/.cwatch/summaries`. The next call shows the stored result immediately. To make the summary again, add `--refresh`. cwatch does not store the `this-week` summary, because the week is not finished.
- In the dashboard, push `s` and select the range. In the summary, push `r` to make it again.

![The summary view](docs/images/summary.png)

Claude Code keeps transcripts for 30 days by default. cwatch cannot summarise older work.

## Scheduled sessions

cwatch can start a Claude Code session at a set time. A Claude session can also schedule a follow-up session itself, because the command is a normal shell command.

```sh
cwatch schedule add --at "2026-12-03 09:00" --dir ~/work/app --prompt-file check.md
cwatch schedule add --at +2h --prompt "Check the deploy and report the result."
cwatch schedule list
cwatch schedule remove <job-id>
```

- `--at` takes a time from now (`+90m`, `+2h`), a local time (`2026-12-03 09:00`), or an RFC 3339 time.
- `--dir` is the working directory of the session. The default is the current directory.
- `--resume SESSION` continues an existing Claude Code session. Without it, the job starts a new session. A new session with a complete prompt is usually more reliable.
- The menu bar agent starts the due jobs. It checks every 30 seconds. It opens a new iTerm2 window and runs `claude` in a login shell of your user, so the session gets your normal PATH and environment.
- If the Mac sleeps at the start time, the job starts when the Mac wakes. Each job starts once.
- `cwatch schedule list --all` also shows the started and failed jobs.
- The menu bar panel shows the next 5 pending jobs under **Scheduled**: the project, the start time, and the time until the start. It shows no prompt text. Point to a row to see the directory and the job ID.

CAUTION: Make sure that the menu bar agent runs (`cwatch doctor`). Without it, no job starts.

## Upgrade

To install the latest release, run:

```sh
cwatch upgrade --check   # show the current and the latest version
cwatch upgrade
```

cwatch downloads the release with `curl`, checks the SHA-256 hash, and replaces its own binary. The hooks keep the same path, so you do not need to run `cwatch setup` again. cwatch restarts the menu bar, so it uses the new version. If you cannot write to the install directory, cwatch prints the `sudo` command to use.

`cwatch upgrade` exists from version 0.3.0. To upgrade from an older version, repeat step 1 of the install.

The menu bar exists from version 0.5.0. After you upgrade from an older version, run `cwatch setup` one time to install it.

## Uninstall

1. Remove the hooks, the menu bar, and the program:

   ```sh
   cwatch uninstall
   sudo rm /usr/local/bin/cwatch
   ```

   If you installed from source, run `make uninstall` in the project directory instead.

   The uninstall removes only the cwatch hooks from your Claude Code settings. Your other settings and hooks do not change. It also stops the menu bar and removes its LaunchAgent.

2. Restart the Claude Code sessions that run.

3. Optional: delete the history.

   ```sh
   rm -rf ~/.cwatch
   ```

---

For the build steps, the commands, and the design, see [DEVELOP.md](DEVELOP.md).

To report a problem or to propose a change, see [CONTRIBUTING.md](CONTRIBUTING.md).
