# Contributing to Strom

Thank you for helping. Bug reports, ideas and pull requests are welcome.

## Principles

Strom is a file manager. Changes should keep to its principles ([PLAN.md](docs/PLAN.md)):

- **Nothing changes on disk without the user.** Every change is shown first and can be undone.
- **Local first.** No accounts, no telemetry, no network unless the user turns it on.
- **Everything works without a language model.** Model features are optional and experimental.
- **The engine uses the Go standard library only.** No third-party Go modules.
- **English-only interface.** Speculative features are proposed in an issue before they are built.

## Getting started

```sh
git clone https://github.com/hub377/Strom.git strom && cd strom
go vet ./... && go test ./...     # runs on macOS and Linux
go run . --no-browser --start ~   # open the printed URL in a browser
```

On a Mac, `bash build-strom.sh` builds and installs the app. See [Building and releasing](docs/BUILDING.md)
for every build option, and [DESIGN.md](docs/DESIGN.md) for the specification.

## Before you open a pull request

1. Keep the change focused on one thing.
2. Run the checks: `bash check.sh` (Linux and macOS), and on a Mac `bash check-strom.sh`. If you changed the
   interface, also run `python3 scripts/smoke_normal.py`.
3. Add or update tests for what you changed.
4. Update the documentation: `README.md`, `docs/USER_GUIDE.md`, `PRIVACY.md` if storage or network behaviour
   changes, and an entry in `CHANGELOG.md`.
5. If the interface changed, regenerate the screenshots with `python3 scripts/docs_screenshots.py`.
   If you changed the Swift shell (`macos/`), add what to try by hand to
   [docs/MAC-CHECKLIST.md](docs/MAC-CHECKLIST.md).
6. After code changes, refresh the code map with `graphify update .` (see [CLAUDE.md](CLAUDE.md)).

## Test data and examples

Use only made-up names in tests, fixtures, screenshots and documentation: no real people, companies or
customers. Use placeholders such as "Example Client A", "Person A" or a home folder named `demo`.

## Reporting bugs

Open an [issue](https://github.com/hub377/Strom/issues) with the Strom and macOS versions, the steps to
reproduce, and what you expected. **Help › Export Diagnostics** creates a zip file with logs (tokens removed)
that you can attach; check it for file names you would rather not share first.

Security problems: see [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contributions are licensed under the [MIT License](LICENSE).
