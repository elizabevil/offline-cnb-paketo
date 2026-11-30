#!/bin/sh
set -eu
exec "$(dirname "$0")/lib.sh" dind distroless
