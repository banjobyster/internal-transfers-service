#!/bin/bash

# Exit immediately if a command exits with a non-zero status.
set -e

echo "Cleaning up any previous test environment..."
docker compose -f docker-compose.test.yml down -v

echo "Starting integration test environment..."

docker compose -f docker-compose.test.yml up --build --exit-code-from integration_tester

echo "Cleaning up test environment..."
# This ensures our environment is always cleaned up.
docker compose -f docker-compose.test.yml down -v

echo "Integration tests finished."