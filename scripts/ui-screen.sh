#!/usr/bin/env bash
# One screen per Mac. Mac UI tests drive the real screen, keyboard and pointer, so they start only when nobody is
# using the computer, and they give way to the person at it.
#   scripts/ui-screen.sh may-run            exit 0 yes, 3 a hold is on, 4 the keyboard or mouse was used recently
#   scripts/ui-screen.sh run -- <cmd...>    wait until a run may start, run the command with the Debug Plumb.app kept
#                                           in front, stop it when a hold starts and run it again once the screen is
#                                           free. After UI_SCREEN_RETRIES stopped runs it exits 75 (HELD), which is
#                                           not a test result.
#   scripts/ui-screen.sh hold [MIN] [why]   you are using the screen: UI runs going now stop, new ones wait
#                                           (default 60 min; ends by itself)
#   scripts/ui-screen.sh free               end the hold
#   scripts/ui-screen.sh status             the hold, the idle time and whether a run may start
# Settings (environment): UI_IDLE_MIN minutes of quiet needed to start (2), UI_SCREEN_RETRIES (6), UI_FORCE=1 skips
# the idle check only (a hold still wins), UI_FRONT the pgrep pattern of the app to keep in front.
# One run at a time is the Makefile's job (XCODE_LOCK around every UI xcodebuild).
set -u
HOLD=${UI_HOLD_FILE:-/tmp/plumb-ui.hold}      # "<until epoch> <why>"
LAST=${UI_LAST_FILE:-/tmp/plumb-ui.last}      # epoch at which our own last run ended cleanly
IDLE_MIN=${UI_IDLE_MIN:-2}
RETRIES=${UI_SCREEN_RETRIES:-6}
FRONT=${UI_FRONT:-/\\.build/dd/Build/Products/Debug/Plumb\\.app/Contents/MacOS/Plumb\$}

say() { echo "$(date '+%T') screen: $*"; }

hold_why() { # prints the reason and returns 0 while a hold is on
  [ -f "$HOLD" ] || return 1
  local until="" why="" now
  read -r until why < "$HOLD"
  now=$(date +%s)
  case "$until" in ''|*[!0-9]*) rm -f "$HOLD"; return 1;; esac
  if [ "$until" -le "$now" ]; then rm -f "$HOLD"; return 1; fi
  echo "the screen is held for $(( (until - now + 59) / 60 )) more min${why:+: $why}"
}

idle_s() { ioreg -c IOHIDSystem 2>/dev/null | awk '/HIDIdleTime/ { print int($NF / 1000000000); exit }'; }

why_not() { # prints why a run may not start now; returns 0 (it may), 3 (a hold is on) or 4 (someone is at this Mac)
  local w s now end
  if w=$(hold_why); then echo "$w"; return 3; fi
  [ "${UI_FORCE:-0}" = 1 ] && return 0
  s=$(idle_s)
  [ -z "$s" ] && return 0
  [ "$s" -ge $(( IDLE_MIN * 60 )) ] && return 0
  # A run's own clicks reset the idle clock: if nobody touched anything since our last run ended, it is still quiet.
  now=$(date +%s); end=$(cat "$LAST" 2>/dev/null); end=${end:-0}
  case "$end" in *[!0-9]*) end=0;; esac
  [ "$end" -gt 0 ] && [ $(( now - end - s )) -le 3 ] && return 0
  echo "the keyboard or mouse was used $s s ago (a run needs $IDLE_MIN min of quiet), so someone is at this Mac"
  return 4
}

nowin_pid=""; nowin_since=0
keep_front() { # keeps the app under test frontmost, and reopens it when it has had no window for 2 s
  local pid front wins app now
  pid=$(pgrep -n -f "$FRONT") || return 0
  front=$(lsappinfo info -only pid "$(lsappinfo front 2>/dev/null)" 2>/dev/null | sed 's/.*=//')
  [ "$front" = "$pid" ] || osascript -e "tell application \"System Events\" to set frontmost of (first process whose unix id is $pid) to true" >/dev/null 2>&1
  wins=$(osascript -e "tell application \"System Events\" to count windows of (first process whose unix id is $pid)" 2>/dev/null)
  if [ "$wins" != 0 ]; then nowin_pid=""; return 0; fi
  now=$(date +%s)
  if [ "$nowin_pid" != "$pid" ]; then nowin_pid=$pid; nowin_since=$now; return 0; fi
  [ $(( now - nowin_since )) -ge 2 ] || return 0
  app=$(ps -o command= -p "$pid" | sed -n 's#\(.*\.app\)/Contents/MacOS/.*#\1#p')
  [ -n "$app" ] && open -a "$app" && say "reopened pid $pid: it had no window for 2 s"
  nowin_since=$now
}

child=""
stop_child() { # the whole process group: SIGTERM, then SIGKILL after 5 s
  [ -n "$child" ] || return 0
  kill -- -"$child" 2>/dev/null
  for _ in 1 2 3 4 5; do kill -0 "$child" 2>/dev/null || return 0; sleep 1; done
  kill -9 -- -"$child" 2>/dev/null
}

run() {
  local attempt=0 held=0 told w rc stopped
  trap 'stop_child; exit 143' TERM INT HUP
  while true; do
    told=""
    while true; do
      w=$(why_not); rc=$?
      [ $rc -eq 0 ] && break
      if [ "$rc" != "$told" ]; then told=$rc; say "waiting: $w"; fi
      sleep 10
    done
    attempt=$((attempt + 1))
    say "START (attempt $attempt): $*"
    set -m; "$@" & child=$!; set +m      # its own process group, so a hold can stop all of it
    stopped=0
    while kill -0 "$child" 2>/dev/null; do
      if w=$(hold_why); then say "STOPPING: $w"; stop_child; stopped=1; break; fi
      keep_front
      sleep 1
    done
    wait "$child"; rc=$?
    child=""
    if [ $stopped -eq 0 ]; then date +%s > "$LAST"; return $rc; fi
    rm -f "$LAST"
    held=$((held + 1))
    if [ $held -gt "$RETRIES" ]; then
      echo "HELD screen: a hold stopped this run $held time(s); gave up. This is not a test result."
      return 75
    fi
    say "HELD: a hold stopped the run (not a result); it runs again when the screen is free ($held of $RETRIES reruns)"
  done
}

verb=${1:-}; [ $# -gt 0 ] && shift
case "$verb" in
  may-run)
    w=$(why_not); rc=$?
    [ $rc -eq 0 ] || echo "screen: not starting: $w"
    exit $rc;;
  run)
    [ "${1:-}" = "--" ] && shift
    [ $# -gt 0 ] || { echo "ui-screen: no command given (put it after --)" >&2; exit 2; }
    run "$@"; exit $?;;
  hold)
    min=60
    case "${1:-}" in ''|*[!0-9]*) ;; *) min=$1; shift;; esac
    echo "$(( $(date +%s) + min * 60 )) $*" > "$HOLD"
    echo "HOLD screen for $min min: UI runs going now stop, new ones wait. End it early: scripts/ui-screen.sh free";;
  free)
    rm -f "$HOLD"; echo "FREE screen";;
  status)
    echo "hold:  $(hold_why || echo none)"
    s=$(idle_s); echo "idle:  ${s:-unknown} s since the last keyboard or mouse input"
    w=$(why_not) && echo "start: a run may start now" || echo "start: a run waits: $w";;
  *)
    echo "usage: scripts/ui-screen.sh may-run | run -- <cmd...> | hold [MIN] [why] | free | status" >&2; exit 2;;
esac
