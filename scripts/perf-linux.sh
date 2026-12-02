#!/bin/sh
# Measures the built Linux app for the perf workflow (.github/workflows/perf.yml):
# time to the first screen, memory and CPU, with no server and connected over
# SSH to the test sshd (test/sshd, 127.0.0.1:2222). Never touches a real server.
#
#   scripts/perf-linux.sh [binary] [runs]
#
# Prints one JSON line per scenario and run. Memory counts the app and every
# process it spawned (WebKitWebProcess, WebKitNetworkProcess): rss_mb is their
# resident memory, pss_mb splits shared pages between the processes sharing
# them, the closest Linux has to what a task manager calls the app's memory.
# Needs a display (xvfb-run) and, for the connected scenarios, make sshd-up.
set -eu

bin=${1:-build/bin/Davish}
runs=${2:-3}
repo=$(cd "$(dirname "$0")/.." && pwd)
[ -x "$bin" ] || { echo "build first: wails build -tags webkit2_41" >&2; exit 1; }
hz=$(getconf CLK_TCK)

# tree <pid>: the pid and all its descendants.
tree() {
  ps -eo pid=,ppid= | awk -v root="$1" '
    { p[NR] = $1; pp[NR] = $2 }
    END { keep[root] = 1
      do { grew = 0; for (i = 1; i <= NR; i++) if (!(p[i] in keep) && (pp[i] in keep)) { keep[p[i]] = 1; grew = 1 } } while (grew)
      for (k in keep) print k }'
}

# mem <pid>: "<rss_mb> <pss_mb> <procs>" of the tree.
mem() {
  rss=0; pss=0; n=0
  for p in $(tree "$1"); do
    [ -r "/proc/$p/smaps_rollup" ] || continue
    set -- $(awk '/^Rss:/ { r = $2 } /^Pss:/ { s = $2 } END { print r + 0, s + 0 }' "/proc/$p/smaps_rollup")
    rss=$((rss + $1)); pss=$((pss + $2)); n=$((n + 1))
  done
  awk -v r="$rss" -v s="$pss" -v n="$n" 'BEGIN { printf "%.1f %.1f %d\n", r / 1024, s / 1024, n }'
}

# ticks <pid>: CPU ticks (user + system) used by the tree so far.
ticks() {
  t=0
  for p in $(tree "$1"); do
    [ -r "/proc/$p/stat" ] || continue
    t=$((t + $(sed 's/^.*) //' "/proc/$p/stat" | awk '{ print $12 + $13 }')))
  done
  echo "$t"
}

# prepare <home> <scenario>: the saved server, its host key and the windows
# to reopen, so the app connects and lays out on its own.
prepare() {
  cfg="$1/.config/davish"
  mkdir -p "$cfg"
  case "$2" in
    noserver)
      printf '{"version":1,"ui":{"tourDone":true}}' >"$cfg/settings.json"
      return ;;
  esac
  printf '{"version":1,"servers":[{"id":"bench1","name":"test-sshd","host":"127.0.0.1","port":2222,"user":"tester","auth":"key","keyPath":"%s"}]}' \
    "$repo/test/sshd/keys/client_ed25519" >"$cfg/servers.json"
  printf '[127.0.0.1]:2222 %s\n' "$(cut -d' ' -f1,2 "$repo/test/sshd/keys/host_ed25519.pub")" >"$cfg/known_hosts"
  layout=""
  case "$2" in
    four-apps)
      i=0
      for a in terminal monitor files docker; do
        layout="$layout${layout:+,}{\"appId\":\"$a\",\"rect\":{\"x\":$((60 + 40 * i)),\"y\":$((60 + 30 * i)),\"w\":900,\"h\":560},\"snap\":null,\"minimized\":false}"
        i=$((i + 1))
      done
      layout=",\"layouts\":{\"bench1\":[$layout]}" ;;
  esac
  printf '{"version":1,"ui":{"activeServer":{"id":"bench1"},"tourDone":true,"settings":{"startup":"last"}%s}}' "$layout" >"$cfg/settings.json"
}

# scenario <name> <settle_s> <sample_s> <run>
scenario() {
  home=$(mktemp -d)
  log=$(mktemp)
  prepare "$home" "$1"
  HOME=$home XDG_CONFIG_HOME="$home/.config" XDG_CACHE_HOME="$home/.cache" DAVISH_BENCH=1 "$bin" 2>"$log" &
  pid=$!
  sleep "$2"
  ready=$(sed -n 's/.*davish-bench ready_ms=\([0-9]*\).*/\1/p' "$log" | head -n 1)
  t0=$(ticks "$pid")
  sleep "$3"
  t1=$(ticks "$pid")
  set -- "$1" "$2" "$3" "$4" $(mem "$pid")
  cmds=$(grep -c '"msg":"command"' "$home/.cache/davish/logs/davish.log" 2>/dev/null || true)
  # A connected scenario that sent nothing never connected: show why.
  if [ "$1" != noserver ] && [ "${cmds:-0}" = 0 ]; then
    echo "--- $1 run $4 did not reach the server; app log and stderr:" >&2
    find "$home" -name 'davish.log' -exec tail -n 30 {} \; >&2 2>/dev/null || true
    tail -n 30 "$log" >&2 || true
  fi
  cpu=$(awk -v a="$t0" -v b="$t1" -v s="$3" -v hz="$hz" 'BEGIN { printf "%.1f", (b - a) / hz / s * 100 }')
  printf '{"os":"linux","scenario":"%s","run":%d,"ready_ms":%s,"rss_mb":%s,"pss_mb":%s,"procs":%s,"cpu_pct":%s,"server_commands":%s}\n' \
    "$1" "$4" "${ready:-null}" "$5" "$6" "$7" "$cpu" "${cmds:-0}"
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
  rm -rf "$home" "$log"
}

printf '{"os":"linux","binary_mb":%s}\n' "$(du -k "$bin" | awk '{ printf "%.1f", $1 / 1024 }')"
for run in $(seq 1 "$runs"); do
  scenario noserver 15 10 "$run"
  scenario connected 30 10 "$run"
  scenario four-apps 40 10 "$run"
done
