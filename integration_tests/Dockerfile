# Start from the official Go image.
FROM golang:1.23-alpine

WORKDIR /app

# Copy and download dependencies first to leverage Docker layer caching.
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the application source code and the test files.
COPY . .

# The command to run the tests.
# The `-v` flag provides verbose output.
# The `.` specifies to run tests in the current directory (`/app/integration_tests`)
CMD ["go", "test", "-v", "./integration_tests/..."]