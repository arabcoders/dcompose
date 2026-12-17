#!/bin/sh
printf '<%s>' "$@" >> "$FAKE_DIR/argv"
printf '\n' >> "$FAKE_DIR/argv"
case "$1" in
 inspect) cat "$FAKE_DIR/inspect"; exit;;
 ps) if [ -f "$FAKE_DIR/container-gone" ]; then exit; fi; exit 8;;
 cp)
  cp -R "$2" "$FAKE_DIR/" || exit 97
  if [ -f "$FAKE_DIR/copy-fail" ]; then echo private-diagnostic >&2; exit 1; fi
  exit 0;;
 exec) shift;;
 *) exit 99;;
esac
if [ "$1" = --user ] || [ "$5" = dcompose-cleanup ]; then
 if [ "$1" = --user ]; then shift 3; else shift; fi
 echo cleanup >> "$FAKE_DIR/cleanups"
 if [ -f "$FAKE_DIR/cleanup-fail" ]; then exit 8; fi
 if [ -f "$FAKE_DIR/cleanup-block" ]; then sleep 300; exit; fi
 case "$1" in
  /.dcompose-shell-*/busybox)
   [ "$2" = rm ] && [ "$4" = "${1%/*}" ] || exit 96
   rm -rf "$FAKE_DIR${1%/*}"
   exit;;
 esac
 exec "$@"
fi
if [ "$1" != -it ]; then
 shift
 case "$1" in
  /.dcompose-shell-*/busybox)
   [ "$7" = "${1%/*}" ] || exit 96
   exec "$FAKE_DIR$1" "$2" "$3" "$4" "$5" "$6" "$FAKE_DIR$7";;
 esac
 if [ -f "$FAKE_DIR/native-missing" ]; then echo private-diagnostic >&2; exit 127; fi
 if [ -f "$FAKE_DIR/engine-fail" ]; then echo private-diagnostic >&2; exit 8; fi
 exec "$@"
fi
shift 3
marker=$1
shift 4
if [ -f "$FAKE_DIR/attach-fail" ]; then
 setsid env "$marker" sh -c 'while :; do sleep 10; done' </dev/null >/dev/null 2>&1 &
 echo $! > "$FAKE_DIR/detached-pid"
 sleep 0.05
 exit 8
fi
if [ -f "$FAKE_DIR/bootstrap-fail" ]; then echo private-diagnostic; exit 125; fi
[ -t 0 ] && [ -t 1 ] && [ -t 2 ] && stty size </dev/tty > "$FAKE_DIR/tty-size" || exit 97
case "$1" in
 /.dcompose-shell-*/busybox)
  [ "$6" = "/.dcompose-shell-${marker#*=}" ] && [ "$1" = "$6/busybox" ] || exit 96
  exec env "$marker" "$FAKE_DIR$1" "$2" "$3" "$4" "$5" "$FAKE_DIR$6";;
esac
env "$marker" "$@"
