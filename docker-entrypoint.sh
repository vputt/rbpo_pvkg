#!/bin/sh
set -eu

if [ -n "${PVKG_SEED_USER_PASSWORD:-}" ] || [ -n "${PVKG_SEED_STAFF_PASSWORD:-}" ]; then
    seed-users
fi

exec server
