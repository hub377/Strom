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

Strom's engine listens on `127.0.0.1` only, needs a random per-launch credential for every request, and rejects
requests from web pages. It reads only the folders you choose, installs no code except signed updates you
allow, and runs your action scripts only when they and their folder belong to you and are not writable by
others. The programs it starts come from fixed system locations (never found through `PATH`), get a minimal
environment, are stopped with everything they started when they time out, and never get an API key or a password
on their command line, where other programs could read it. What Strom stores, and where, is described in
[PRIVACY.md](PRIVACY.md).

The engine has three credentials, one per job ([PLAN.md](docs/PLAN.md) AD-1, [DESIGN.md](docs/DESIGN.md) §3):

* **The window's token** is put into the start page only when the page is opened with the launch key that the
  engine gives to whoever started it (the Strom app's private pipe, or the terminal). A program that simply
  asks for the start page gets a page without a token. A browser window the engine opens itself gets a key that
  works once and expires after two minutes. In a browser the page keeps the token in memory only, so it never
  reaches the browser's files on disk (its saved session or cache); reloading the page there needs the link
  again. The addresses of the preview's pictures, videos and PDFs carry it: the Strom app opens no address of
  the engine outside its window, and does not offer WebKit's menu items that would copy, share or download one;
  the page does not let them be dragged out of the window either.
* **The command line and agents** use the only credential written to disk (`instance.json`, readable only by
  you). It can check that Strom runs, show a file in the window, and call the agent routes, which see only the
  folders you share with agents. Everything else is refused. A file it shows opens in a new tab, in the
  background once you have used the window, so it never replaces your selection while you work with it.
* **The Strom app** will get a credential of its own, sent to the engine through a private pipe. It alone will
  reach the bridge through which the app answers model and PDF-text requests for the engine.

Still open (until the Strom app sends its own credential; the engine already accepts it): the app of this
version reads the window's token from the start page, so the bridge also accepts the window's token while the
engine runs inside the app. A program on the same Mac cannot get that token any more, but the window's own
scripts can reach the bridge. Programs running under your account can of course read your files directly;
what the engine no longer does is give them more than the command-line credential allows. Reports about other
ways to reach the engine are welcome.
