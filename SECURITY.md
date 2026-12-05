# Security policy

## Supported versions

Security fixes are made on `main` and ship in the next release. Only the latest release, and the latest
`main` installed through Homebrew (`strom-dev`), are supported.

## Reporting a vulnerability

Please **do not open a public issue** for a security problem.

Report it privately through GitHub: open the repository's **Security** tab and choose **Report a
vulnerability**. If that option is not available, open an issue that asks for a private contact, without any
details of the problem.

Please include:

- the Strom version (Strom › About Strom, or `strom --version`) and your macOS version
- whether it is a normal or an experimental build (`STROM_EXPERIMENTAL=1`)
- the steps to reproduce, and what an attacker could do

You will get an answer as soon as possible. Once a fix is released, the report can be published with credit,
if you want.

## Scope and design

Strom's engine listens on `127.0.0.1` only, needs a random per-launch token for every request, and rejects
requests from web pages. It reads only the folders you choose, installs no code except signed updates you
allow, and runs your action scripts only when they and their folder belong to you and are not writable by
others. What Strom stores, and where, is described in [PRIVACY.md](PRIVACY.md).

Known limitation: another program running on the same Mac can obtain the engine's token from its start page.
A fix is planned ([PLAN.md](docs/PLAN.md), AD-1). Reports about other ways to reach the engine are welcome.
