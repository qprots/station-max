#!/bin/sh
set -e
DIR="$(cd "$(dirname "$0")" && pwd)"
zig cc -target aarch64-linux-musl -static -Os -s -Wall -Wextra -I"$DIR/include" -o "$DIR/station-ledd" "$DIR"/src/*.c -lm -lpthread
ls -lh "$DIR/station-ledd"
