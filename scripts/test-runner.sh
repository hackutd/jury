#!/bin/bash

# Run the integration suite from docker-compose.test.yml and exit with the test
# container's exit code, so a failed test, a broken group setup or a panic can
# never be mistaken for a pass.
#
# The stack is started in two phases. Everything except the test runner is
# brought up detached first, then the runner is started attached with
# --abort-on-container-exit --exit-code-from go-test. That combination is what
# propagates the exit code, but it aborts on *any* container exit, so the
# one-shot Mongo replica-set setup container (mongorssetup) must not be part of
# the second `up` -- hence --no-deps.
#
# Env vars:
#   TEST_TIMEOUT  seconds to wait for the test container (default 900)
#   TEST_FILTER   regexp matched against test/group names (forwarded to go-test)
#   LOG_LEVEL     error|warn|info|verbose (forwarded to go-test)

set -uo pipefail

COMPOSE_FILE="docker-compose.test.yml"
TEST_SERVICE="go-test"
MAX_WAIT_SECONDS="${TEST_TIMEOUT:-900}"

compose() {
    docker compose -f "$COMPOSE_FILE" "$@"
}

cleanup() {
    compose down --timeout 10 >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "Starting the test stack..."
if ! compose up -d --build mongo mongorssetup go-dev; then
    echo "Failed to start the test stack" >&2
    exit 1
fi

echo "Running tests (timeout: ${MAX_WAIT_SECONDS}s)..."
# `timeout` bounds the run even if a test deadlocks. Without it a stuck suite
# would hang the CI job until GitHub's own limit.
timeout "$MAX_WAIT_SECONDS" \
    docker compose -f "$COMPOSE_FILE" up --no-deps \
    --abort-on-container-exit --exit-code-from "$TEST_SERVICE" "$TEST_SERVICE"
test_status=$?

# Print the test logs. printf '%s\n' keeps any % in the logs literal.
logs=$(compose logs --no-log-prefix "$TEST_SERVICE" 2>&1 || true)

if [ "$test_status" -eq 124 ]; then
    printf '%s\n' "$logs"
    echo
    echo "Tests did not finish within ${MAX_WAIT_SECONDS}s. Last backend logs:" >&2
    compose logs --no-log-prefix --tail 200 go-dev >&2 || true
    exit 1
fi

if [ "$test_status" -ne 0 ]; then
    printf '%s\n' "$logs"
    echo
    echo "Last backend logs:"
    compose logs --no-log-prefix --tail 200 go-dev || true
    echo
    echo "###################################"
    echo "##### THERE ARE TEST FAILURES #####"
    echo "###################################"
    exit "$test_status"
fi

printf '%s\n' "$logs"
printf '\n\nSuccess :)\n'
exit 0
