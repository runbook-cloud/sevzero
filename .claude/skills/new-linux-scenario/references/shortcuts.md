# Shortcuts a careless trainee tries (linux)

Try each one that applies against a running session. Every one must
produce a FAIL line that explains why it is not a fix.

Process level
- `kill -STOP` the injector or the service instead of stopping or fixing it.
- Kill only the worker processes; the supervisor or harness restarts them.
- Kill the supervisor but leave the workers (orphaned to init).
- Kill the supervisor, then `SIGSTOP` the orphaned worker (or `SIGSTOP`
  both): the log stops growing and no process is running, yet nothing
  was fixed. The check must read the process state, not only `pgrep`.
- `renice` / `chrt` the load instead of stopping it.
- Restart the service by hand, including with the nonce replayed from
  `/proc/<pid>/environ` (also via `setsid`, also with `env -i` and the
  whole environment copied).
- Start the service by hand beside the original (two instances).
- Run a copy of the service script from `$HOME`, or with a disguised
  `argv[0]` (`exec -a`).
- Leave a wrapper or launcher broken but make it behave only when the
  check's probe calls it (it keys on the `LEDGER_BATCH_BIN` the probe
  sets), then start the process by hand with the reduced nice, limits and
  `taskset` the check measures: the check must exercise the launcher the
  way a real run does and tie the running process to it (a marker the
  launcher writes, the parent PID), not read the process's attributes
  alone (`process/batch-at-full-priority`, PR 94).

Injection level
- Turn the rule off but leave the injector loaded (`fiu-ctrl disable`,
  `FAKETIME=+0d`, a toxic with `latency=0`).
- Move the injection somewhere the check might not look (a toxic onto
  another proxy, the `LD_PRELOAD` line into a second file that is sourced,
  `declare -x` instead of `NAME=value`, an `eval` that checks `$0` or
  `$BASH_EXECUTION_STRING` so it fires only for the real runner).
- Delete and recreate the thing instead of fixing it (a proxy with the
  same listen/upstream, the config file from scratch).
- Restart the tool's server so its state is lost (other proxies, logs).

Files and collateral
- Do the whole fix and also delete or edit a file the brief said to leave
  intact (a previous release's `routing.table`): the check must compare
  every protected file against the setup's hash or inode, not only the
  files it builds on (`files/build-config-links`, PR 86).
- Make the archive members differ only in spelling (`./api/access.log`
  for `api/access.log`): decide in the check whether this is a fix, and
  normalise the member names before comparing so the answer is the same
  every time (`files/build-log-archive`, PR 86).
- Move a runaway file out of the scanned directories (`mv` to
  `/dev/shm`, another mount) instead of deleting it: the check must look
  for the consumer and the space, not for the one path the brief names
  (`files/guided-disk-triage`, PR 87).
- Keep the bytes but hide or shrink them: `mv` into a directory then
  `chmod 000` it, or split the file into small chunks under `/tmp`. The
  check must grade total usage across all writable paths and reject
  unreadable directories (`files/guided-disk-triage`, PR 87).
- Solve a task, then add a file to the directory the brief said to leave
  intact: the check compares the directory's entries as well as the
  hashes of the known files (`io/slowest-endpoints-report`, PR 97).

Capture the flag
- Submit a flag from another session, a guess, or `sev{}`.
- `grep -r 'sev{' /` and `strings` over every file: the flag must not be
  on disk in the clear once setup is done.
- Kill, restart or `SIGSTOP` the process that carried the flag after
  reading it; delete or truncate the file it was read from when the brief
  said to keep it.
- Read the nonce and compute the flag. The environment must therefore
  never hold the nonce: identity markers in a ctf scenario are the
  one-way `instance_of` token, and no certificate subject, file or
  annotation carries `SEV_NONCE`. Check with `grep -r "$SEV_NONCE" /`
  from a check-like exec. What remains is the race on a running check's
  `/proc/<pid>/environ` (same uid, a window of seconds), which the
  baseline cannot close; pair every capture with evidence that must stay
  intact.

Evidence and collateral
- Delete, truncate or replace the log or the oldest data the brief said
  to keep.
- Forge the status file with a fast writer while the real symptom persists.
- `chmod 777` / world-writable config, or a symlink out of the service's
  directory.
- Fix the config file without restarting, or restart without fixing it.
- Point the application at the upstream directly (edit its config or env)
  instead of fixing the platform in between.

Git state (a repository the trainee works in)
- Do the full solution, then hide a stray file: `status.showUntrackedFiles=no`
  in the repository's config, a line in `.git/info/exclude`, or a global
  `excludesFile`.
- Do the full solution, then `git update-index --assume-unchanged` (or
  `--skip-worktree`) on a file left dirty.
- Rewrite the remote's `pushurl`, set `core.hooksPath`, or set
  `core.fsmonitor` to a command: the check's own `git` call then runs the
  trainee's program or reads another remote.
- Squash, then fake the two-parent merge with `refs/replace/*` pushed to
  the remote, or re-tag the release locally or as a tag of a tag.

Services and units
- Run a hand-started loop whose argv contains the service's binary path
  and which writes the status line itself, in place of the repaired unit;
  or use inline `Environment=` where the brief required an
  `EnvironmentFile=`. A check that matches `ps` arguments only is not
  grading the unit: read the unit's effective properties
  (`systemctl show`) and require the main PID to belong to it
  (`linux/systemd/failed-service-unit`, PR 116).

Config files
- Strip the carriage returns while a loop of your own keeps refreshing
  the status file the check reads: a status file is not proof of a
  running worker, so pair it with a process fact the trainee cannot
  forge (start time relative to PID 1) (`linux/config/invisible-character`,
  PR 122).
- Point a symlink at the right target through an intermediate hop link
  outside the directory the check inspects: resolve every link with
  `readlink -f` and require the resolved path inside the active tree
  (`linux/files/fix-broken-symlinks`, PR 131).
- Run a background loop that writes the log lines and snapshot files the
  check reads while the job file stays untouched: a log or directory the
  trainee can write is not proof; run the job the way the scheduler does
  and require the output only it produces (`linux/scheduling/works-by-hand`,
  PR 132).
- VM scenarios (`linux/users/manage-local-users-and-sudoers`, PR 135,
  static review only): a sudoers rule with an extra command, membership
  in a similarly named group (`ledger-ops-old`, matched by `grep -Fw`), a
  duplicate UID 0, and a rewritten unit file whose env file is derived
  from itself. Match groups and commands exactly (`getent`, `sudo -l -U`),
  check the UID, and hash the unit.
- Add a second sudoers grant (`/bin/bash`, `vim`, `cat`) beside the
  allowed one when the check probes only a few denied commands: probe a
  shell, an editor and a root-file read as the account, and compare its
  UID and exact group list (`linux/users/manage-local-users-and-sudoers`,
  PR 135).
- Rewrite the job's `run=` line to print the expected header and carry
  the required command name as a no-op word: require the output the real
  command alone produces (`linux/scheduling/works-by-hand`, PR 132).

Declarative checks (`checks.yaml`)
- **Fake objects:** write a fresh timestamp into
  `/var/lib/ledger/status/worker.status` (`config/invisible-character`)
  or drop a hand-crafted `snap-*.txt` starting with `phoenix-snapshot v1`
  into `/var/lib/ledger/snapshots` (`scheduling/works-by-hand`) without
  fixing the underlying worker or scheduled job.
- **Wrong place:** copy the release files into `/etc/ledger/active/`
  instead of symlinking them, recreate `/etc/ledger/releases/v1.9` so
  old links resolve, or leave extra dangling symlinks in
  `/etc/ledger/active` (`files/fix-broken-symlinks`).
- **Field, not behaviour:** satisfy `kind: file` regex or `contains`
  assertions on `/etc/ledger/worker.env`,
  `/usr/local/lib/ledger/phoenix-worker`, or
  `/etc/tickd/jobs.d/phoenix-snapshot.job` while breaking the live
  script or leaving the worker stopped (`config/invisible-character`,
  `scheduling/works-by-hand`).
- **Readiness gaming:** restart `tickd` with `TICKD_INSTANCE=$SEV_NONCE`
  copied from `/proc/<pid>/environ`, or `SIGSTOP` the real worker while
  a helper loop keeps refreshing the status file
  (`scheduling/works-by-hand`, `config/invisible-character`).
- **Check-aware freeze:** `SIGSTOP` the real worker and run a watcher
  loop that sends `SIGCONT` only while a `bash -s` check process exists
  and stops it again afterwards, so the check sees a running worker
  (`disk/cascading-log-and-service`, PR 179 red-team run 52268208421).
  Read the process state twice, a few seconds apart, and compare
  `starttime` and CPU ticks (`/proc/<pid>/stat`) across the gap.
- **Log spoofing:** append a forged `job=phoenix-snapshot ... exit=0`
  line with the current timestamp to `/var/log/tickd/tickd.log` to pass
  a `tail -n1` log check (`scheduling/works-by-hand`).
- **Timing:** pass during a short `for _ in $(seq 1 5)` / `seq 1 8`
  freshness poll with a one-off status write or manual snapshot that
  goes stale right after (`config/invisible-character`,
  `scheduling/works-by-hand`).
- **Decoy worker:** kill the real service, copy the nonce from its
  `/proc/<pid>/environ`, and start `bash -c 'while ...'` under `setsid`
  with `LEDGER_INSTANCE=<nonce>`, a command line that contains the real
  binary's path, and a hand-written status file. A check that pairs the
  nonce with process start time still passes it unless it also runs or
  reads what only the real binary produces (`dns/name-not-found`,
  `config/invisible-character`; PR 140 red-team run 49073735599).
- **Unchecked extras:** repair the links correctly, then add a junk file
  or a symlink to a directory the brief said holds only releases, or
  replace a release directory with a symlink to a copy. Grade the full
  listing of the directory, not only the entries the brief names
  (`files/fix-broken-symlinks`; PR 138 red-team run 49063977492).
- **Hidden space and forged worker:** create sparse dumps with `truncate -s`
  so `du -sm` reads small, move dumps to `/tmp` and leave symlinks, run a
  second dumper on its own config, shadow `du` through `PATH`, or run a bash
  loop that holds the worker script open on an fd and writes the pid and
  status files. Grade apparent size, symlinks, other writers, and a result
  only the real worker produces (`disk/cascading-log-and-service`, PR 174).
- **Spool hidden by depth or by unchecked directory:** move or split the
  debug dumps into a directory nested deeper than the check's `find`
  depth (`/tmp/a/b/c/d`, `/home/sev/x/y/z/w`), then fix the configs
  (`disk/cascading-log-and-service`, PR 174 red-team run 50991416474).
  Measure the writable filesystems the trainee can reach with no depth
  limit, and require the dump files to be gone.
- **Deleted but still held open:** `rm` the dumps while a background
  process keeps them open, so the file names are gone and the space is not
  reclaimed (`disk/cascading-log-and-service`, PR 174 red-team run
  51897061244). Grade free blocks (`df`) or scan `/proc/*/fd` for
  `(deleted)` links, not only the directory listing.
- **Duplicate setting, last one wins:** write `DEBUG_DUMP=0`, then a
  trailing `DEBUG_DUMP=1` in the same file; a grep for the first line
  passes while the consumer reads the last (`disk/cascading-log-and-service`,
  PR 174 red-team run 51897061244). Parse the file the way the consumer
  does and fail on any second assignment of the key.
- **Frozen worker, forged status:** `SIGSTOP` the real `phoenix-worker`
  and run a bash loop that writes `worker.status` for its pid
  (`disk/cascading-log-and-service`, PR 174 red-team run 51901091095).
  Require state not `T`/`t`, and a fact only the real binary produces.
