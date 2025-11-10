FROM golang:1.25.3-alpine3.21 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .

# Build API, migration tool, and seeds
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o api ./main.go
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o migrate ./db/migrate/main.go
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o seed ./db/seed

# Use debug variant which includes busybox shell
FROM gcr.io/distroless/static-debian11:debug

WORKDIR /app

COPY --from=builder /app/api /app/api
COPY --from=builder /app/migrate /app/migrate
COPY --from=builder /app/seed /app/seed
COPY --from=builder /app/db/migrations /app/db/migrations
COPY --from=builder /app/db/seed /app/db/seed

EXPOSE 8000

ENTRYPOINT ["/app/api"]
