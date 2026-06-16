# lapsed

[![CI](https://github.com/phrypy/lapsed/actions/workflows/ci.yml/badge.svg)](https://github.com/phrypy/lapsed/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/phrypy/lapsed?sort=semver)](https://github.com/phrypy/lapsed/releases/latest)
[![License: MIT](https://img.shields.io/github/license/phrypy/lapsed)](LICENSE)

**Find the scheduled jobs that silently died.**

A cron job or a launchd agent stops firing — a typo'd path, a schedule that can never match, a script you deleted, a run that exits non-zero — and nothing tells you. You find out weeks later, when the backup you needed isn't there. The failure is invisible because nothing *failed loudly*; the job just quietly stopped.

`lapsed` reads the scheduled jobs you already have and shows you which ones have lapsed. No instrumentation, no agent, no telemetry — and it never calls a job dead unless it can prove it.

![lapsed flagging a never-fires, an orphaned, and a malformed job in a crontab](assets/demo.gif)

```
$ lapsed

lapsed · 6 jobs · 3 healthy · 2 lapsed

  ✓ com.backup.daily           healthy          next 2026-06-18 03:00
        launchd · 0 3 * * * · /usr/local/bin/backup.sh --full
  ✗ com.sync.photos            last-run-failed  OS recorded last exit 1
        launchd · every 1h · /usr/local/bin/sync --token ***
  ✗ clean-tmp                  never-fires      schedule matches no real date within 5 years
        cron · 0 0 30 2 * · /usr/bin/clean-tmp          ← Feb 30, fires never
  ✗ deploy                     orphaned         program does not exist: /opt/old/deploy.sh
        cron · 0 * * * * · /opt/old/deploy.sh
  · com.spotlight.helper       event-only       runs on an event, not a time schedule
        launchd · event · /usr/libexec/helper
  · com.vendor.daemon          unverified       no readable schedule; not enough to judge
        launchd · (no schedule read)
```

The two red lines are the whole point: a backup whose last run failed, and a cleanup job scheduled for a date that will never come. Both were invisible until now. (Note the `***` — secrets in command-lines are redacted before they ever hit your screen.)

## Install

```sh
# Homebrew
brew install phrypy/tap/lapsed

# Go
go install github.com/phrypy/lapsed@latest
```

Single static binary, no runtime, no network, no telemetry.

## Usage

```sh
lapsed                       # check this user's cron + launchd jobs
lapsed --ci                  # exit 1 if anything has lapsed (use in CI or a digest)
lapsed --crontab ./crontab   # lint a crontab FILE (e.g. in CI before you deploy it)
lapsed --only launchd        # only launchd agents
lapsed --json                # machine-readable (schemaVersion-tagged)
lapsed --list-quirks         # show the sourced facts lapsed relies on
lapsed --no-redact           # show full command-lines (off by default for a reason)
```

### Get a heads-up instead of remembering to look

A checker you have to remember to run can't catch what you've forgotten. Opt into a daily digest and a one-line login alert — it reaches you only when something has actually lapsed:

```sh
lapsed install             # daily digest + a login alert (launchd on macOS, cron elsewhere)
lapsed uninstall           # removes both, cleanly
```

`install` is fully reversible: a single guarded block in your shell rc and one scheduled job (which `lapsed` then watches like any other — it keeps an eye on its own digest).

## How it decides (and why it stays quiet)

An X-ray tool is only worth running if you trust its verdicts, so `lapsed` only ever makes a claim it can prove. Every job lands in exactly one state:

| Status | Meaning | How it's proven |
|---|---|---|
| `healthy` | will fire again, no recorded failure | next-fire computed; no failure signal |
| `never-fires` | a valid schedule that can never match | no match within 5 years (e.g. Feb 30) |
| `malformed` | the schedule can't be parsed | parser rejects it |
| `orphaned` | runs a program that doesn't exist | absolute path missing on disk |
| `last-run-failed` | the OS recorded a non-zero last exit | `launchctl` LastExitStatus |
| `disabled` | present but switched off | the job's own config |
| `event-only` | runs on load/boot/watch, not a clock | not time-scheduled, so "lapsed" doesn't apply |
| `unverified` | couldn't read enough to judge | **not a claim** — an admission |

The last row is the important one. When `lapsed` can't fully read a job (a binary plist, an exotic schedule), it says `unverified` — never `dead`. A false "your job is dead" is the one bug that would make this tool worthless, so silence is the default and a red verdict has to be earned.

## Scope (v1)

`lapsed` ships only deterministic, verifiable checks. v1 is deliberately bounded:

- **macOS-first:** launchd + cron. (`cron` works anywhere; **systemd** timers are the hardened v1.1, gated behind differential tests against `systemctl`.)
- **Structured signals only** for "did it run": `launchctl` exit status — **no log scraping**. Logs differ per distro and version and are a false-positive minefield; cron, which records no last run, stays `unverified` unless a job writes its own marker.
- **Current user only.** Other users' crontabs and system-wide agents need root and are out of scope on purpose.
- **Redaction on by default.** See above.

Things that can cry wolf don't ship unless they're opt-in and clearly labeled. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Contributing

The easiest contribution is a **sourced row in [`sources.toml`](sources.toml)** — a per-scheduler, per-platform fact `lapsed` relies on, with a citation. Every row needs a source and a date, validated in CI. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT © Brian Yong
