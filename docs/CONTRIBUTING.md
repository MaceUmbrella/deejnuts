# Contributing

deej nuts is a small fork of [deej](https://github.com/omriharel/deej). Claude Code (an AI coding tool) wrote most of it, and it is not much tested. Help with tests and fixes is welcome.

## Report a problem

1. Open an issue in this repository.
2. Write your deej nuts version (General > What is new) and your Windows version.
3. Write the steps that cause the problem, what you expected and what happened.
4. Attach `logs\deej-latest-run.log` from the settings folder (General > Files). Remove personal data first.

## Send a change

1. Read [HOW-IT-WORKS.md](HOW-IT-WORKS.md) for a tour of the code and [BUILDING.md](BUILDING.md) to build it.
2. Keep every platform compiling (Windows, Linux, macOS).
3. Run `go test ./pkg/...` before you open a pull request.
4. Add a note for your change to `CHANGELOG.md` and copy it to `pkg/deej/settings/changelog.md` (a test checks that they match).
5. Write text that users see in simple, short sentences.
