<picture>
  <source media="(prefers-color-scheme: dark)" srcset="logo-dark.svg">
  <img src="logo.svg" alt="kronk" width="420">
</picture>

[![CI](https://github.com/janpgu/kronk/actions/workflows/ci.yml/badge.svg)](https://github.com/janpgu/kronk/actions/workflows/ci.yml)
[![Go 1.25+](https://img.shields.io/badge/go-1.25+-00ADD8?style=flat&logo=go&logoColor=white)](go.mod)
[![MIT license](https://img.shields.io/badge/license-MIT-green?style=flat)](LICENSE)
![Windows, macOS and Linux](https://img.shields.io/badge/platform-windows%20%7C%20macos%20%7C%20linux-lightgrey?style=flat)

# Cron with a memory

Schedule a command. Come back tomorrow and ask what happened.

From the directory containing `backup.py`, schedule it for 2am every night, run it once now, and check the result.

```sh
kronk every night -- python3 backup.py
kronk trigger backup
kronk why backup
```

Kronk stores jobs and run history in SQLite. After `kronk setup`, cron or Windows Task Scheduler wakes Kronk every minute. It runs due jobs, saves their output and exit codes, then exits.

[Install](#install) · [Schedule a job](#schedule-a-job) · [Commands](#commands) · [Schedules](#schedules)

## Try a success and a failure

The first backup succeeds. Then we rename the input file and run the same job again. `kronk why backup` shows both results and the error that explains the failure.

<details>
<summary>Run the demo with Kronk, Python 3 and a POSIX shell</summary>

The demo uses a temporary directory and a separate database. You can skip `kronk setup`.

```sh
(
  set -e
  demo=$(mktemp -d)
  cd "$demo"
  export KRONK_DB="$PWD/demo.db"
  cat > backup.py <<'PYTHON'
from pathlib import Path
from shutil import copyfile

if not Path("data.txt").is_file():
    raise SystemExit("data.txt is missing")
copyfile("data.txt", "backup.txt")
print("Backup complete")
PYTHON

  echo "Pull the lever." > data.txt
  kronk every night -- python3 backup.py
  kronk trigger backup

  mv data.txt data.old
  kronk trigger backup
  kronk why backup
)
```

</details>

```text
backup (active)
Last success: 2026-12-23 22:27:06 CET (exit 0, attempt 1)
Last failure: 2026-12-23 22:27:06 CET (exit 1, attempt 1)
stderr: "data.txt is missing"
Next run: 2026-12-24 02:00:00 CET
```

Wrong lever. The failure stays in history and the job is still scheduled for 2am.

<img src="https://media1.tenor.com/m/mcS-PaTlDawAAAAd/pull-the-lever-wrong-lever.gif" alt="Kronk pulls the wrong lever and opens a trapdoor" width="360">

---

## Install

### macOS and Linux via Homebrew

```sh
brew install janpgu/kronk/kronk
```

For automatic scheduling, run `kronk setup` once after installing or upgrading from v0.3.0. It registers a stable Homebrew path with cron so future upgrades keep working.

### Windows via Scoop

```powershell
scoop bucket add kronk https://github.com/janpgu/scoop-kronk
scoop install kronk
```

Run `kronk setup` once to enable automatic scheduling or replace the old VBScript task. This also re-enables a disabled task. Skip setup to leave Task Scheduler unchanged.

Windows packages include `kronk-tick.exe` alongside `kronk.exe`. The launcher runs `kronk tick` every minute without opening a console. Jobs use your signed-in account’s permissions. Kronk stores no Windows password.

**Locking the screen is fine.** The PC must be awake and you must be signed in. If you sign out or the computer sleeps, the next tick after you return picks up overdue jobs. It runs each due job once, even if several intervals passed.

To pause the task, run `Disable-ScheduledTask -TaskPath '\' -TaskName 'kronk'` in PowerShell.

If Microsoft Defender quarantines Kronk, leave it quarantined and check Protection History. Include the release version, architecture and detection name when reporting the issue. Keep local job data and private paths out of public reports.

### Build from source

Building from source requires Go 1.25+. The pure Go SQLite driver needs no C compiler.

```sh
go install github.com/janpgu/kronk@latest
```

For automatic scheduling on Windows, also install the launcher in the same directory.

```powershell
go install -ldflags="-H=windowsgui" github.com/janpgu/kronk/cmd/kronk-tick@latest
```

Run `kronk setup` to enable automatic scheduling.

---

## Schedule a job

Use `every` to run a program directly. Put Kronk flags before `--` and the program and its arguments after it. In this example, `sync.py` receives `Team files` as one argument.

```sh
kronk every 5 minutes --name sync --retries 2 -- python3 sync.py --target "Team files"
```

Use `add` for pipelines and redirection. Kronk passes the command string to `sh -c` on Unix or `cmd /C` on Windows.

```sh
kronk add "python3 report.py | gzip > report.gz" --name report --schedule "every friday"
```

Check the schedule, working directory and recent runs.

```sh
kronk status
kronk show sync
kronk history --job sync
```

- **Job names.** Without `--name`, `every` uses the program or a recognized script name. For example, `python3 backup.py` becomes `backup`.
- **Working directory.** Run `add`, `every` or `edit` from your project directory. Kronk saves it for new jobs and records a failure if it disappears. Older jobs without a saved directory inherit Kronk's working directory.
- **Environment.** Kronk doesn't save your environment. Use an absolute executable path if the scheduler has a different `PATH`. Keep secrets out of commands, arguments and output since Kronk stores them in SQLite.
- **Editing jobs.** In `kronk edit`, programs scheduled with `every` appear as JSON arrays. To copy a program, duplicate its line, give it a new name, and leave the array intact.

---

## Commands

| Command | Description |
|---|---|
| `kronk every <schedule> [flags] -- <program> [args...]` | Schedule a program with literal arguments |
| `kronk add <cmd> --name <name> --schedule <schedule> [flags]` | Schedule a shell command |
| `kronk status` | Show all jobs and their next run time |
| `kronk show <name>` | Show all details for a single job |
| `kronk pause <name>` | Pause a job without removing it |
| `kronk resume <name>` | Resume a paused job |
| `kronk why <name>` | Show the last success, failure and error output |
| `kronk history [--job <name>] [--limit N]` | Show recent runs (default 20) |
| `kronk tick [--verbose]` | Run all due jobs |
| `kronk run` | Run in the foreground and tick every 30 seconds |
| `kronk trigger <name>` | Run a job immediately |
| `kronk remove <name>` | Remove a job and its history |
| `kronk prune [--days N]` | Delete finished runs older than N days (default 30) |
| `kronk edit` | Edit all jobs in `$EDITOR` |
| `kronk export [--file jobs.json]` | Export all job definitions to JSON |
| `kronk import <file> [--overwrite]` | Import job definitions from a JSON file |
| `kronk setup` | Register Kronk with the system scheduler |
| `kronk doctor` | Print config and setup instructions |
| `kronk version` | Print the Kronk version |

Both `every` and `add` accept [`--retries N`](#failures-and-retries) and [`--timeout N`](#timeouts).

All commands accept `--db <path>`. Kronk checks this flag first, then the `KRONK_DB` environment variable, then the platform default (`~/.kronk/kronk.db` on Unix, `%APPDATA%\kronk\kronk.db` on Windows).

---

## Schedules

For phrases starting with `every`, use the phrase directly, as in `kronk every night -- python3 backup.py`. With `kronk add`, pass the full phrase or a cron expression to `--schedule`, such as `--schedule "twice a day"` or `--schedule "0 2 * * *"`.

| Input | Cron |
|---|---|
| `every minute` | `* * * * *` |
| `every 5 minutes` | `*/5 * * * *` |
| `every hour` | `0 * * * *` |
| `every 6 hours` | `0 */6 * * *` |
| `every day` | `0 9 * * *` |
| `every day at 9am` | `0 9 * * *` |
| `every day at 3:30pm` | `30 15 * * *` |
| `every night` | `0 2 * * *` |
| `every morning` | `0 7 * * *` |
| `every monday` | `0 9 * * 1` |
| `every monday at 9am` | `0 9 * * 1` |
| `every weekday` | `0 9 * * 1-5` |
| `every weekend` | `0 10 * * 6,0` |
| `twice a day` | `0 9,21 * * *` |

Kronk rejects schedules with no match in the next five years, such as February 31. If a previously saved job has an impossible schedule, the first tick that finds it due reports the error and clears its deadline without running it. Correct the schedule with `kronk edit`.

---

## Failures and retries

```sh
kronk every hour --retries 3 -- python3 flaky.py
kronk trigger flaky
kronk why flaky
```

Each occurrence starts at attempt 1. With `--retries 3`, failures make up to three more attempts eligible after 2, 4 and 8 seconds respectively. Each retry runs on the first tick after its delay. The default scheduler ticks once a minute, so a two-second delay can mean waiting nearly a minute.

Success or exhausted retries schedule the next regular occurrence. A failed command stays visible in history even while its schedule is `active`. Old jobs marked `failed` stay disabled until you explicitly run `kronk resume <name>`.

`trigger` starts a fresh occurrence immediately and replaces any pending retry on an active schedule. On a paused or previously disabled job it runs just once and leaves the schedule disabled. A command failure is recorded as a run result. The CLI itself can exit successfully after recording a nonzero command exit.

`why` looks through retained history and shows the latest recorded success and failure with start times, exit codes and attempts. It shows up to the last 500 characters of the failure's stderr, falling back to stdout. It reports when no outcome or output is available.

---

## Export and import

Back up your job definitions with `export`. Use `import` to restore them on the destination machine.

```sh
kronk export --file jobs.json
kronk import jobs.json
```

Without `--file`, `export` writes to stdout. You can pipe the definitions over SSH to a host with `/dev/stdin`.

```sh
kronk export | ssh remote-host kronk import /dev/stdin
```

Review commands and absolute `working_dir` paths before importing on another machine. Exports include arguments and schedule status. History, pending retries and environment variables stay out of the export. Older JSON without a directory uses the inherited directory. Use a version that supports `every` on both machines when moving jobs with literal arguments.

`import` skips existing names. Pass `--overwrite` to replace their definitions. Disabled jobs stay disabled until you run `resume`.

---

## Timeouts

```sh
kronk every night --name export --timeout 300 -- python3 long_export.py
```

`--timeout` is in seconds. In this example, if the process is still running after five minutes, Kronk kills it and records a failure with `killed: exceeded timeout of 300s` in stderr. A timeout of `0` (the default) means no limit.

---

## How it works

Each `tick` checks for active jobs whose next run is due. It runs them one at a time and records each result and the next scheduled time together. For a foreground loop that ticks every 30 seconds, use `kronk run`.

Kronk and its child share a per-job OS lock. Concurrent ticks skip a locked job and recheck the schedule after acquiring the lock. Empty `<database>.job-<id>.lock` files beside the database are safe to leave in place. Don't delete them while jobs might be running. Use a local filesystem and keep commands in the foreground. Detached children and programs that close inherited handles can escape this protection.

An open run appears as `unfinished`. If Kronk stops mid-run, the next due tick or trigger that acquires the lock marks the old run `interrupted` and starts a new execution. The original exit code and duration are unknown. An interrupted command may already have done some work, so make jobs safe to repeat.

Unfinished runs from older versions lack lock information. **Verify that the old command has stopped** before using `kronk trigger --recover <name>` to close the old record and run the job immediately.

---

## Contributing

Bug reports and pull requests are welcome. Open an issue first for anything beyond small fixes. Run `go vet ./...` and `go test ./...` before submitting.
