<picture>
  <source media="(prefers-color-scheme: dark)" srcset="logo-dark.svg">
  <img src="logo.svg" alt="kronk" width="420">
</picture>

# Cron with a memory

Schedule your own commands. Come back tomorrow and ask what happened.

For example, if your backup script is called `backup.py`, schedule it for 2am each night and check its history with `why`.

```sh
kronk every night -- python backup.py
kronk why backup
```

Kronk stores your jobs and run history in SQLite. Cron or Windows Task Scheduler wakes it up every minute. Kronk runs what's due, saves the output and exit code, then exits.

## Try a success and a failure

This demo uses Python 3 and a POSIX shell. It runs in a temporary directory with its own database. You can try it without registering a scheduler.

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

Example output from `why` follows. Times will vary.

```text
backup (active)
Last success: 2026-12-23 22:27:06 CET (exit 0, attempt 1)
Last failure: 2026-12-23 22:27:06 CET (exit 1, attempt 1)
stderr: "data.txt is missing"
Next run: 2026-12-24 02:00:00 CET
```

Wrong lever. The failure stays in history and the job is still scheduled for 2am.

<img src="https://media1.tenor.com/m/mcS-PaTlDawAAAAd/pull-the-lever-wrong-lever.gif" width="360">

[![CI](https://github.com/janpgu/kronk/actions/workflows/ci.yml/badge.svg)](https://github.com/janpgu/kronk/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.25+-00ADD8?style=flat&logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-green?style=flat)
![Platform](https://img.shields.io/badge/platform-windows%20%7C%20macos%20%7C%20linux-lightgrey?style=flat)

---

## Install

**macOS / Linux via Homebrew:**

```sh
brew install janpgu/kronk/kronk
kronk setup
```

Run `kronk setup` once after installing or upgrading from v0.3.0. It registers a stable Homebrew path with cron so future upgrades keep working.

**Windows via Scoop:**

```powershell
scoop bucket add kronk https://github.com/janpgu/scoop-kronk
scoop install kronk
```

Run `kronk setup` once to enable automatic scheduling or replace the old VBScript task. This also re-enables a disabled task. Skip setup to leave Task Scheduler unchanged.

Windows packages include `kronk-tick.exe` alongside `kronk.exe`. The launcher runs `kronk tick` every minute without opening a console. Jobs use your signed-in account’s permissions. Kronk stores no Windows password.

**Locking the screen is fine.** The PC must be awake and you must be signed in. If you sign out or the computer sleeps, the next tick after you return picks up overdue jobs. It runs each due job once, even if several intervals passed.

To pause the task, run `Disable-ScheduledTask -TaskPath '\' -TaskName 'kronk'` in PowerShell.

If Microsoft Defender quarantines Kronk, leave it quarantined and check Protection History. Include the release version, architecture and detection name when reporting the issue. Keep local job data and private paths out of public reports.

**Or build from source:**

```sh
go install github.com/janpgu/kronk@latest
```

For automatic scheduling on Windows, also install the launcher in the same directory.

```powershell
go install -ldflags="-H=windowsgui" github.com/janpgu/kronk/cmd/kronk-tick@latest
```

Then run `kronk setup` to register with the system scheduler.

Building from source requires Go 1.25+. The pure Go SQLite driver needs no C compiler.

---

## Schedule a job

```sh
kronk every night -- python backup.py
kronk every 5 minutes --name sync --retries 2 -- python sync.py --target "Team files"
kronk add "python report.py | gzip > report.gz" --name report --schedule "every friday"
kronk status
kronk history --job backup
```

- **Use `every` for programs.** Put Kronk flags before `--`. The program receives the arguments after it directly, including spaces and flags. The default name comes from the program or a recognized script such as `backup.py`. Use `--name` to choose another. In `kronk edit`, these commands appear as JSON arrays. To copy a program, duplicate its line, give it a new name, and leave the JSON array intact.
- **Use `add` for shell commands.** Supply one command string for `sh -c` on Unix or `cmd /C` on Windows. This supports pipelines and redirection.
- **Run from your project directory when adding a job.** Kronk saves that directory for new jobs created with `add`, `every` or `edit`. Check it with `kronk show backup`. A missing directory causes a recorded failure. Older jobs without a saved directory inherit the directory of the process running Kronk.
- **Check the scheduler's environment.** Kronk doesn't save a copy of your environment. Use an absolute executable path if your scheduler has a different `PATH`. Keep secrets out of commands, arguments and output since these can be stored in SQLite.

---

## Commands

| Command | Description |
|---|---|
| `kronk every <schedule> [flags] -- <program> [args...]` | Schedule a program with literal arguments |
| `kronk add <cmd> --name <n> --schedule <s> [--retries N] [--timeout N]` | Add a new job |
| `kronk status` | Show all jobs and their next run time |
| `kronk show <name>` | Show all details for a single job |
| `kronk pause <name>` | Pause a job without removing it |
| `kronk resume <name>` | Resume a paused job |
| `kronk why <name>` | Show the last success, failure and error output |
| `kronk history [--job <n>] [--limit 20]` | Show recent run history |
| `kronk tick [--verbose]` | Run all due jobs |
| `kronk run` | Long-running mode: tick every 30 seconds |
| `kronk trigger <name>` | Run a job immediately |
| `kronk remove <name>` | Remove a job and its history |
| `kronk prune [--days N]` | Delete finished runs older than N days (default 30) |
| `kronk edit` | Edit all jobs in $EDITOR |
| `kronk export [--file jobs.json]` | Export all job definitions to JSON |
| `kronk import <file> [--overwrite]` | Import job definitions from a JSON file |
| `kronk setup` | Register kronk with the system scheduler |
| `kronk doctor` | Print config and setup instructions |
| `kronk version` | Print the kronk version |

**Flags available on all commands:**

| Flag | Description |
|---|---|
| `--db <path>` | Use a specific database file |

Kronk checks the `--db` flag first, then the `KRONK_DB` environment variable, then the platform default (`~/.kronk/kronk.db` on Unix, `%APPDATA%\kronk\kronk.db` on Windows).

---

## Schedules

Use a natural language schedule or a raw cron expression with `--schedule`.

Kronk rejects schedules with no match in the next five years, such as February 31. If a previously saved job has an impossible schedule, the first tick that finds it due reports the error and clears its deadline without running it. Correct the schedule with `kronk edit`.

| Input | Cron |
|---|---|
| `every minute` | `* * * * *` |
| `every 5 minutes` | `*/5 * * * *` |
| `every hour` | `0 * * * *` |
| `every 6 hours` | `0 */6 * * *` |
| `every day at 9am` | `0 9 * * *` |
| `every day at 3:30pm` | `30 15 * * *` |
| `every night` | `0 2 * * *` |
| `every morning` | `0 7 * * *` |
| `every monday` | `0 9 * * 1` |
| `every monday at 9am` | `0 9 * * 1` |
| `every weekday` | `0 9 * * 1-5` |
| `every weekend` | `0 10 * * 6,0` |
| `twice a day` | `0 9,21 * * *` |
| `0 2 * * *` | passed through as-is |

---

## Failures and retries

```sh
kronk add "python flaky.py" --name flaky --schedule "every hour" --retries 3
kronk why flaky
```

Each occurrence starts at attempt 1. With `--retries 3`, failures make up to three more attempts eligible after 2, 4 and 8 seconds respectively. Each retry runs on the first tick after its delay. The default scheduler ticks once a minute, so a two-second delay can mean waiting nearly a minute.

Success or exhausted retries schedule the next regular occurrence. A failed command stays visible in history even while its schedule is `active`. Old jobs marked `failed` stay disabled until you explicitly run `kronk resume <name>`.

`trigger` starts a fresh occurrence immediately and replaces any pending retry on an active schedule. On a paused or previously disabled job it runs just once and leaves the schedule disabled. A command failure is recorded as a run result. The CLI itself can exit successfully after recording a nonzero command exit.

`why` looks through retained history and shows the latest recorded success and failure with start times, exit codes and attempts. It shows up to the last 500 characters of the failure's stderr, falling back to stdout. It reports when no outcome or output is available.

---

## Export and Import

Back up your job definitions or move them to another machine:

```sh
kronk export --file jobs.json
kronk import jobs.json
```

Without `--file`, `export` prints to stdout so you can pipe it:

```sh
kronk export | ssh remote-host kronk import /dev/stdin
```

Review commands and absolute `working_dir` paths before importing on another machine. Exports include arguments and schedule status. History, pending retries and environment variables stay out of the export. Older JSON without a directory uses the inherited directory. Use a version that supports `every` on both machines when moving jobs with literal arguments.

`import` skips existing names. Pass `--overwrite` to replace their definitions. Disabled jobs stay disabled until you run `resume`.

---

## Timeouts

```sh
kronk add "python long_export.py" --name export --schedule "every night" --timeout 300
```

`--timeout` is in seconds. If the process is still running after that many seconds, kronk kills it and records the run as failed with `killed: exceeded timeout of Ns` in stderr. A timeout of `0` (the default) means no limit.

---

## How it works

Each `tick` checks for active jobs whose next run is due. It runs them one at a time and records each result and the next scheduled time together. For a foreground loop that ticks every 30 seconds, use `kronk run`.

Kronk and its child share a per-job OS lock. Concurrent ticks skip a locked job and recheck the schedule after acquiring the lock. Empty `<database>.job-<id>.lock` files beside the database are safe to leave in place. Don't delete them while jobs might be running. Use a local filesystem and keep commands in the foreground. Detached children and programs that close inherited handles can escape this protection.

An open run appears as `unfinished`. If Kronk stops mid-run, the next due tick or trigger that acquires the lock marks the old run `interrupted` and starts a new execution. The original exit code and duration are unknown. An interrupted command may already have done some work, so make jobs safe to repeat.

Unfinished runs from older versions lack lock information. **Verify that the old command has stopped** before using `kronk trigger --recover <name>` to close the old record and run the job immediately.

---

## Contributing

Bug reports and pull requests are welcome. Open an issue first for anything beyond small fixes. Run `go vet ./...` and `go test ./...` before submitting.
