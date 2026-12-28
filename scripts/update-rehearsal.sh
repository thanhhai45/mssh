#!/usr/bin/env bash
set -euo pipefail

work=${1:?usage: scripts/update-rehearsal.sh <empty directory>}
port=18765
current=2.0.3
next=2.0.4
root=$(cd "$(dirname "$0")/.." && pwd)

mkdir -p "$work"
work=$(cd "$work" && pwd)
if [ -n "$(ls -A "$work")" ]; then
    echo "$work is not empty" >&2
    exit 1
fi

source=$work/source
served=$work/served
files=$served/download/v$next
mkdir -p "$source" "$files" "$served/latest" "$work/home" "$work/Applications"
rsync -a --exclude .git --exclude build/bin --exclude docs --exclude .superpowers "$root/" "$source/"
cd "$source"

keys=$(go run ./internal/update/sign keygen)
MSSH_UPDATE_KEY=$(printf '%s\n' "$keys" | sed -n 's/^MSSH_UPDATE_KEY (secret): //p')
public=$(printf '%s\n' "$keys" | sed -n 's/^publicKey: //p')
export MSSH_UPDATE_KEY
flags="-X mssh/internal/update.baseURL=http://127.0.0.1:$port -X mssh/internal/update.publicKey=$public"

build() {
    version=$1
    shift
    jq --arg version "$version" '.info.productVersion = $version' wails.json > wails.next
    mv wails.next wails.json
    wails build -skipbindings -platform "darwin/$(go env GOARCH)" -ldflags "$flags" "$@" > "$work/build-$version.log" 2>&1
}

build "$next"
ditto -c -k --keepParent build/bin/mssh.app "$files/mssh-v$next-macos-universal.zip"
build "$current" -s
ditto build/bin/mssh.app "$work/Applications/mssh.app"

for name in "mssh-v$next-windows-amd64-installer.exe" "mssh-$next-x86_64.AppImage" \
    "mssh_${next}_amd64.deb" "mssh_${next}_arm64.deb" "mssh-$next-1.x86_64.rpm" "mssh-$next-1.aarch64.rpm"; do
    echo "not a real package" > "$files/$name"
done
go run -ldflags "$flags" ./internal/update/sign release "$files" "$next"
mkdir -p "$served/latest/download"
cp "$files/update.json" "$files/update.json.sig" "$served/latest/download/"

cat <<TEXT
Serve the update:
  python3 -m http.server $port --bind 127.0.0.1 --directory "$served"
Open $current with a database of its own:
  open -n --env HOME="$work/home" "$work/Applications/mssh.app"
TEXT
