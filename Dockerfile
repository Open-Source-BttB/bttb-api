FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Generate Swagger docs
# RUN go install github.com/swaggo/swag/cmd/swag@latest
# RUN swag init

# Build both the API and migration tool
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o api ./main.go
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o migrate ./cmd/migrate/main.go

# Use debug variant which includes busybox shell
FROM gcr.io/distroless/static-debian11:debug

WORKDIR /app

COPY --from=builder /app/api /app/api
COPY --from=builder /app/migrate /app/migrate
COPY --from=builder /app/migrations /app/migrations

EXPOSE 8000

ENTRYPOINT ["/app/api"]
