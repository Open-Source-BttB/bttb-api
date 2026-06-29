# Contributing

Thank you for considering contributing to this project! We welcome bug reports, feature requests, documentation improvements, and code contributions.

## Getting Started

1. Fork the repository and clone your fork.
2. Copy `.env.example` to `.env` and fill in the required values.
3. Start the local stack:

```bash
docker compose up -d
```

4. Run the API with live reload:

```bash
go run .
# or with Air:
air -c .air.toml
```

5. Apply database migrations:

```bash
go run db/migrate/main.go -up
```

## Development Workflow

1. Create a feature branch from `main`:

```bash
git checkout -b feature/my-feature
```

2. Make your changes and ensure the code compiles:

```bash
go build ./...
```

3. Run tests:

```bash
go test ./...
```

4. Commit with a clear, descriptive message.
5. Push your branch and open a Pull Request.

## Pull Request Guidelines

- Keep PRs focused on a single change.
- Include a clear description of what changed and why.
- Add or update tests for new functionality.
- Ensure `go vet ./...` and `go build ./...` pass.
- Update documentation if your change affects public APIs or configuration.

## Reporting Bugs

Open an issue with:

- A clear title and description.
- Steps to reproduce.
- Expected vs. actual behavior.
- Go version, OS, and any relevant environment details.

## Feature Requests

Open an issue describing:

- The problem you're trying to solve.
- Your proposed solution (if any).
- Any alternatives you've considered.

## Code Style

- Follow standard Go conventions (`gofmt`, `go vet`).
- Keep functions focused and well-named.
- Avoid unnecessary comments; let the code speak for itself.
- Use structured logging (`zap`) rather than `fmt.Println`.

## License

By contributing, you agree that your contributions will be licensed under the [MIT License](LICENSE).
