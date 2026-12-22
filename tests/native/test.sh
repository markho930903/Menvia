#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
if [[ "${MENVIA_TEST_PROBE:-}" != "yes" ]]; then
    echo "Set MENVIA_TEST_PROBE=yes to test only the temporary Menvia status item."
    exit 2
fi
if pgrep -x MenuProbe >/dev/null; then echo 'A probe is already running';exit 1; fi
mkdir -p "$HOME/Applications"
probeDir=$(mktemp -d "$HOME/Applications/MenviaCheck-XXXXXXXX")
testApp="$probeDir/MenuProbe.app"
probeExe="$testApp/Contents/MacOS/MenuProbe"
lsregister=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
probe_pid() {
    local pid
    for pid in $(pgrep -x MenuProbe); do
        # Launch Services may resolve symlinks in the user's home directory.
        if [[ "$probeExe" -ef "$(ps -ww -p "$pid" -o comm=)" ]]; then
            echo "$pid"
            return 0
        fi
    done
    return 1
}
cleanup() {
    local pid
    if pid=$(probe_pid); then
        kill -TERM "$pid" 2>/dev/null || true
        sleep .3
    fi
    if [[ -x "$lsregister" && -d "$testApp" ]]; then
        "$lsregister" -u "$testApp" >/dev/null 2>&1 || true
    fi
    rm -rf -- "$probeDir"
}
trap cleanup EXIT
mkdir -p "$testApp/Contents/MacOS"
cp tests/native/Info.plist "$testApp/Contents/"
clang -fobjc-arc -framework Cocoa tests/native/probe.m -o "$probeExe"
clang -fobjc-arc -framework Cocoa -framework ApplicationServices tests/native/check.m -o "$probeDir/observe"
codesign --force --sign - "$testApp"
/usr/bin/open -gj -n "$testApp"
sleep 3
probe_pid >/dev/null
export MENVIA_AX_PROBE="$probeDir/observe"
go test -count=1 -v ./internal/mac -run 'OwnDisposableMenu|DisposableProbeStaleRepair'
go test -count=1 -v . -run LiveGuardian
