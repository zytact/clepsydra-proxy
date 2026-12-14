#!/usr/bin/env bash

case "$(uname -s)" in
  MINGW* | MSYS*)
    EXE=.exe
    native_path() { cygpath -w "$1"; }
    write_agy_shim() {
      printf '@"%s" "%%~dp0agy" %%*\r\n' "$(cygpath -w "$(command -v bash)")" >"$1/agy.cmd"
    }
    start_isolated_proxy() {
      local state="$1" bin="$2" config="$3" home
      home="$(cygpath -w "$state/home")"
      mkdir -p "$state/home/AppData/Local"
      (cd "$state/run" && HOME="$state/home" USERPROFILE="$home" LOCALAPPDATA="$home\\AppData\\Local" \
        PATH="$state/agy:/usr/bin:/c/Windows/System32" \
        "$bin" --config "$(cygpath -w "$config")" >"$state/proxy.out" 2>&1 &
        echo $! >"$state/proxy.msyspid"
        cat "/proc/$!/winpid" >"$state/proxy.pid")
    }
    stop_isolated_proxy() {
      local state="$1"
      [ -f "$state/proxy.pid" ] && taskkill //PID "$(cat "$state/proxy.pid")" //T //F >/dev/null 2>&1
      rm -f "$state/proxy.pid" "$state/proxy.msyspid"
    }
    ;;
  *)
    EXE=
    native_path() { printf '%s\n' "$1"; }
    write_agy_shim() { :; }
    start_isolated_proxy() {
      local state="$1" bin="$2" config="$3"
      (cd "$state/run" && HOME="$state/home" PATH="$state/agy:/usr/local/bin:/usr/bin:/bin" setsid bash -c 'echo $$ >"$0/proxy.pid"; exec "$1" --config "$2"' \
        "$state" "$bin" "$config" >"$state/proxy.out" 2>&1 &)
    }
    stop_isolated_proxy() {
      local state="$1" pid
      [ -f "$state/proxy.pid" ] || return 0
      pid="$(cat "$state/proxy.pid")"
      kill -- -"$pid" 2>/dev/null || kill "$pid" 2>/dev/null
      for _ in $(seq 1 40); do
        kill -0 "$pid" 2>/dev/null || break
        sleep 0.25
      done
      kill -0 "$pid" 2>/dev/null && kill -9 "$pid" 2>/dev/null
      rm -f "$state/proxy.pid"
    }
    ;;
esac
