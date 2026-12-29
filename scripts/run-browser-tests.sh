#!/bin/sh
# Runs the browser tests against the server that test/browser has started. In CI
# they run in the official Playwright image, which contains all three browsers.
set -eu
cd "$(dirname "$0")/../web"

if [ -n "${PLAYWRIGHT_IMAGE:-}" ]; then
    exec docker run --rm --network host --ipc host --user "$(id -u):$(id -g)" --env HOME=/tmp \
        --env TEST_ORIGIN --env TEST_KEY_HASH --env TEST_USERNAME --env TEST_PASSWORD --env TEST_BROWSERS \
        --volume "$PWD:/web:ro" --workdir /web "$PLAYWRIGHT_IMAGE" npm run test:browser
fi
exec npm run test:browser
