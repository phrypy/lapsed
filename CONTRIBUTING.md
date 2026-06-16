# Contributing to lapsed

The most valuable contribution is **adding a sourced scheduler fact** to
[`sources.toml`](sources.toml), or a fixture that catches a wrong verdict. Both
make `lapsed` more correct for more people, which is the only thing that matters
for a tool whose whole value is being trusted.

## Add a scheduler fact (the 3-step PR)

1. **Add a block to [`sources.toml`](sources.toml):**

   ```toml
   [[quirk]]
   scheduler = "systemd"           # cron | launchd | systemd
   platform = "linux"              # darwin | linux | all
   topic = "timer-next-elapse"     # short slug
   detail = "One or two sentences describing the behavior lapsed relies on."
   source = "https://man7.org/linux/man-pages/man5/systemd.timer.5.html"  # REQUIRED
   last_verified = "2026-06-17"    # REQUIRED: the date you confirmed it
   ```

2. **Cite a real source.** A man-page, vendor doc, changelog, or commit that
   proves the behavior. PRs without a verifiable source can't be merged — an
   unsourced fact is how this tool would ship a false positive, which is the one
   thing that kills trust in an X-ray.

3. **Open the PR.** CI runs `go test ./...`, which includes a check that
   `sources.toml` is valid. If it's green, you're done.

## What belongs in v1

`lapsed` ships only **deterministic, verifiable** checks — things provable from
a job's config or a signal the OS itself recorded. We deliberately do **not**
add:

- log scraping to infer "did it run" (heterogeneous, distro-specific, a
  false-positive minefield — structured exit signals only),
- runtime hooks or always-on daemons,
- any heuristic that can cry wolf.

If a proposed check can produce a false "your job is dead", it needs to be
opt-in and clearly labeled, or it doesn't ship. When in doubt, open an issue.

## Reporting a wrong verdict

If `lapsed` calls a job `never-fires`, `orphaned`, `malformed`, or
`last-run-failed` and it's actually fine, that's the **highest-priority bug**.
Open an issue with the job (redacted is fine), the schedule, and what the
scheduler actually does. Include `lapsed --json` output if you can.

## Code changes

```sh
go test ./...     # must pass
go vet ./...      # must be clean
gofmt -l .        # must print nothing
```

- Keep the core honest: a negative verdict must be **provable**. Anything we
  can't prove is `unverified`, never an alarm.
- New parsing behavior needs a fixture or table test — especially the
  next-fire math (cron / launchd calendar intervals), which is the place a
  wrong "never fires" would slip in.
