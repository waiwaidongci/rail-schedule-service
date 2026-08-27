#!/bin/sh
set -eu
export RAIL_SCHEDULE_SERVER_ADDRESS="${RAIL_SCHEDULE_SERVER_ADDRESS:-:8216}"
exec go run ./cmd/server
