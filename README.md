# Canvi

A canvas for your tailnet — or for the machines behind your own reverse proxy.
Agents publish pages, reports, design canvases, decks, documents, sheets and
whiteboards with one command. People open the link in a browser, comment, and
edit by hand. Comments go back to the agent session that published.

It is one Go binary with no dependencies, one folder of data, and no accounts.
Who a request is comes from the identity header it arrives with: on a tailnet
`tailscale serve` sets it, and `serve --trust-proxy` lets your own reverse proxy
set it instead. There is nothing else to log in to.

> **This is a fork.** [`0xVirlx/canvi`](https://github.com/0xVirlx/canvi) is a
> personal fork of [**sybil-solutions/canvi**](https://github.com/sybil-solutions/canvi).
>
> All original code, design, documentation and credit belong to the upstream
> authors, Sybil Solutions. Everything good here is theirs; this fork only adds
> the changes listed under
> [Changes from upstream](#changes-from-upstream-sybil-solutionscanvi).
>
> Synced with `upstream/main` through
> [`d60390e`](https://github.com/sybil-solutions/canvi/commit/d60390e5ec738a1cc60ec40be32b0fd74fb921e4),
> which brings PRs [#14](https://github.com/sybil-solutions/canvi/pull/14),
> [#15](https://github.com/sybil-solutions/canvi/pull/15) and
> [#16](https://github.com/sybil-solutions/canvi/pull/16): Machine Chat, static
> site publishing, fleet backups, and the richer Sheet and Doc editors.
>
> On top of that this fork adds an opt-in way to run Canvi as a container behind
> a reverse proxy you already have (such as Caddy) instead of `tailscale serve`,
> plus storage maintenance, agent-delivery and thread-ID changes, CI and Go unit
> tests. It also does a pass on the phone layout, on the Slides and design canvas
> navigation, and on the smaller things that make Sheet, Whiteboard, Doc and the
> shell behave the way a person expects. Every default is unchanged. For the
> canonical project, up-to-date releases and the authoritative docs, go to
> [sybil-solutions/canvi](https://github.com/sybil-solutions/canvi). How the
> container deployment works is in [`deploy/README.md`](deploy/README.md).

## What it does

- **Publish anything an agent can write as HTML.** `canvi publish report.html`
  prints a link. Every publish is a new version; nothing is overwritten
  silently, and any version can be opened or restored.
- **Five built-in kinds** besides plain pages: `design` (artboards you select,
  restyle and retype in place), `slides`, `doc`, `sheet` (with formulas) and
  `whiteboard`. Several people, and agents, can work in one at once.
- **Start one yourself.** **New** in the sidebar makes any of the five, empty,
  in its own editor. A doc is written like any document: a bar for styles,
  lists, tasks, tables, pictures and links; `/` for the same from the
  keyboard; `# `, `- `, `[] `, `**bold**` as in Markdown; and pasted Markdown
  or rich text becomes clean document structure.
- **Comments that reach the agent.** Point at something on the page, write a
  comment, press **Send to agent**. It arrives in the agent session that
  published the page, as that session's next turn.
- **Chat with your machines.** The **Chat** rail starts a dedicated T3 thread
  on an online machine or sends another prompt to it. Chat history belongs to
  the artifact and is private to the person who started it.
- **Useful editors.** Sheets have range styling, alignment, number formats,
  fill colours, formula-aware fill down, row/column tools and CSV import.
  Documents hold image and video uploads, captions, sizing, and YouTube/Vimeo
  embeds that load only after Play is pressed.
- **Backups across your machines.** `canvi backup` replicates timestamped,
  verified archives to the machines in your fleet file; restore is always to a
  new folder, never over live data.
- **Publish anywhere.** Plain pages, documents with media, and read-only
  sheets export as static sites. `canvi site github` publishes an existing
  repository with your own `gh` login, without force-pushing.
- **Save what you see.** Any item saves as a PNG or a PDF, prints, or downloads
  as the HTML it was written in. On a design canvas that is the selected
  artboard at full size, or every artboard as a page of one PDF.
- **Works on a phone.** Two fingers move and scale a canvas or a whiteboard;
  any other page zooms the way the browser does.
- **A cover of your own.** The picture across the top of the gallery is one of
  two built in or one you add, which stays in your browser. **Move the
  picture** in the Cover menu lets you drag and zoom it to choose what shows.
- **Sharing by login.** Everything is private until you share it: with everyone
  the canvas admits (`--access tailnet` — your whole tailnet, or everyone your
  proxy lets in), or with one person as viewer, commenter, interactor or
  editor.
- **Pages are sandboxed.** A published page is untrusted code: it has no
  origin, no cookies, no access to the API, and no network beyond its own
  files and a short list of script and font CDNs.
- Only an artifact's editor can start a machine chat. The chat is visible only
  to its owner, prompt text is signed by their login, and a reply is accepted
  only from the matching T3 thread on the chosen machine.
- **Any agent can use it.** The interface is a command line and a skill file.
  Nothing is specific to one model or harness.

## Set it up

There are two ways to host it, and one command line talks to either. Pick one,
then set up each machine that publishes.

### Option A — a container behind your own reverse proxy

No Tailscale anywhere. Clone this fork, bring the container up, and let the
proxy you already run terminate TLS and set the identity header:

    git clone https://github.com/0xVirlx/canvi.git
    cd canvi/deploy
    mkdir -p data
    docker compose up -d --build

The compose file runs `serve --addr 0.0.0.0:7070 --trust-proxy
--identity-header Remote-User`, which is what lets the server listen off
loopback and take the login from a header your proxy sets. Keep the site off the
public internet: with `--trust-proxy`, whoever can reach the port is whoever the
proxy says they are. [`deploy/README.md`](deploy/README.md) has the Caddy
snippet, the DNS record, the smoke test, the client setup and the blob sweep.

### Option B — a tailnet host with `tailscale serve`

If you use Tailscale with MagicDNS and HTTPS certificates turned on, and the
host is Linux with systemd:

    curl -fsSL https://raw.githubusercontent.com/0xVirlx/canvi/main/install.sh | bash -s -- server

It prints the canvas's address, and puts the server behind `tailscale serve`,
which answers on the tailnet and nowhere else.

### Every machine that publishes, with either option

    curl -fsSL https://raw.githubusercontent.com/0xVirlx/canvi/main/install.sh | bash -s -- https://YOUR-CANVI-URL

[`install.sh`](install.sh) puts the command in `~/.local/bin`, installs the two
skills in every agent harness it finds, writes one rule into each harness's
instructions file so that agents use Canvi as the canvas, and runs `canvi node`
as a user service wherever it finds the `t3` command. Run it again with no
argument to update.

That script installs this fork's releases. Set `CANVI_REPO` before it to take
the build from another fork, upstream included:
`CANVI_REPO=sybil-solutions/canvi bash -s -- server`.

To build it yourself (Go 1.25 or newer, standard library only):
`cd canvi && go build -o canvi .`. [`deploy.sh`](deploy.sh) builds from a
checkout and installs on a list of your own machines over SSH.

Or hand a tailnet host to an agent: give it
[`canvi/skills/canvi-deploy/SKILL.md`](canvi/skills/canvi-deploy/SKILL.md) and
say "set up Canvi". That skill covers the checks to make first, updating,
moving, removing, and what to do when something fails, and it is written for the
`tailscale serve` path; for the container, point the agent at
[`deploy/README.md`](deploy/README.md).

### Try it on one machine

No tailnet and no reverse proxy: give it a stand-in identity.

    canvi serve --dev-user you@example.com --addr 127.0.0.1:7070
    CANVI_URL=http://127.0.0.1:7070 canvi publish report.html

On a real host, the same command line works against either option:

    canvi publish report.html --msg "First draft"
    # id: k3f9x2…   version: 1   url: https://YOUR-CANVI-URL/a/k3f9x2…

## The command line

| | |
|---|---|
| `canvi publish FILE\|DIR [--id ID] [--msg M]` | publish a page, or a new version of one |
| `canvi edit ID PATH --old A --new B` | change one piece of text in a published file |
| `canvi new design\|slides\|doc\|sheet\|whiteboard --title T` | make one of the built-in kinds; prints how to fill it |
| `canvi get ID [PATH] [--dir D] [--v N]` | read an artifact, one file, or all of it into a folder |
| `canvi ls`, `canvi log ID`, `canvi restore ID N`, `canvi rm ID --yes` | list, history, bring back a version, delete |
| `canvi share ID [--access tailnet\|private] [--grant who=role] [--revoke who]` | who may see and do what |
| `canvi doc set\|get\|update\|ls\|load\|rm ID PATH` | the small JSON documents a page keeps its state in |
| `canvi site export ID --dir DIR` | write a static-site bundle for any host |
| `canvi site github ID --repo OWNER/REPO` | publish to GitHub Pages on the chosen branch |
| `canvi backup [copy\|list]`, `canvi backup restore MACHINE BACKUP` | replicate, inspect and safely restore fleet snapshots |
| `canvi chat ls\|reply ID SESSION` | read a machine chat or answer from its agent |
| `canvi comment ls\|add\|reply\|resolve\|send ID` | read and answer comment threads |
| `canvi events`, `canvi node`, `canvi doctor`, `canvi skill` | follow changes, deliver comments, check the setup, print the skill |
| `canvi gc [--data DIR] [--dry-run] [--min-age 1h]` | remove blobs no version names; safe while serving |

`canvi` alone prints the full list.

## The two skills

- [`canvi`](canvi/skills/canvi/SKILL.md) is how an agent uses the canvas:
  publish, edit, read and answer comments. `canvi skill` prints it.
- [`canvi-deploy`](canvi/skills/canvi-deploy/SKILL.md) is how an agent sets
  Canvi up, updates it and repairs it. `canvi skill deploy` prints it.

Both are plain text for any agent with a shell. `install.sh` puts them in
every harness it finds.

## Security

The short version, with the detail in
[`canvi/README.md`](canvi/README.md#security):

- **Who you are is a header, and there is nothing else to leak.** No passwords,
  cookies or keys exist. By default the server listens on loopback only, takes
  the login from the header `tailscale serve` sets, and answers 421 under any
  other host name. `--trust-proxy` is the one way to move that boundary: it lets
  the server listen off loopback and trusts the header your own proxy sets
  (`--identity-header`, `Remote-User` in the deploy files), so whoever can reach
  the port is whoever the proxy says they are — which makes the proxy's network
  rules the access control.
- Private by default. What you were not given answers 404.
- A published page runs in a sandbox with no origin. Its only way out is a
  message to the viewer, which allows what that version declared and nothing
  else, and the server checks the viewer's role again.
- A comment reaches an agent only when an editor sends it, quoted, with each
  line signed by the login that wrote it.

In December 2026 it was tested by four attacking agent sessions, each with the
source and a server of its own: the network edge, access control, the browser
side, and the agent side. They reported 31 findings. Twenty-six are fixed, and
every fix in the code but one has an end-to-end test (the exception is a five-minute
deadline on uploads, which a test would have to wait out). The five that
remain are limits of the design, written down under
[Known limits](canvi/README.md#known-limits-stated-plainly).

## Tests

    cd canvi && go vet ./... && go test ./...                 # the Go unit tests
    cd canvi && go build -o canvi . && node test/e2e.mjs      # needs Node 22+ and chromium

The 21 Go tests in [`canvi/server_test.go`](canvi/server_test.go) and
[`canvi/store_test.go`](canvi/store_test.go) are unit tests, and they are this
fork's: the names a thread may carry, a store that closes its streams, the GC
sweep and its cutoff, the reverse-proxy identity header, `--replace` on a typed
artifact, and upstream's machine list and chat rail behind that header. The 60
end-to-end tests start the real server, drive it with the real command line as
an agent would, and open real pages in headless Chromium as a person would. Only
the `t3` command is replaced by a stub.

The unit tests stand in for the `tailscale serve` front end by setting the same
header directly, which is what the reverse-proxy mode uses too; the end-to-end
run needs no Tailscale either.

## What is in this repository

- [`canvi/`](canvi/) is the program: a small standard-library Go server and plain JavaScript.
  [`canvi/README.md`](canvi/README.md) explains how it is put together.
- [`install.sh`](install.sh) sets one machine up; [`deploy.sh`](deploy.sh)
  builds from a checkout and does the same on a list of machines.
- [`Dockerfile`](Dockerfile) and [`deploy/`](deploy/) are this fork's container
  deployment: a compose file, a Caddy snippet and a guide, for running behind a
  reverse proxy you already have.
- [`canvi/skills/`](canvi/skills/) holds the two skills.

## Changes from upstream (`sybil-solutions/canvi`)

Nothing here changes what Canvi does out of the box: with no new flag and no new
environment variable, `serve`, `node`, publishing and delivery behave exactly as
upstream does.

### Operations, deployment and storage

- **Reverse proxy, opt-in.** `serve --trust-proxy [--identity-header NAME]`
  widens the listening address to something other than loopback and takes the
  login from `NAME` (default `Tailscale-User-Login`) instead of refusing to
  start. Without `--trust-proxy`, `serve` still insists on a loopback address
  and `tailscale serve`, and requests under any host but its own are still
  refused with 421.
- **Container lifecycle.** `SIGTERM` and `SIGINT` now stop the server
  gracefully: open `/api/events` streams are ended, running handlers get ten
  seconds to finish, the event log is closed, and `serve` exits 0 on a signal,
  so `docker stop` does not report a failure. A second signal ends the process
  at once.
- **Storage maintenance.** `canvi gc [--data DIR] [--dry-run] [--min-age 1h]`
  removes blobs no version names. It reads every version before deleting
  anything and removes nothing at all if one of them cannot be read, and it
  keeps blobs newer than `--min-age` so an upload in progress is never taken. It
  can run while the server is up. `serve --gc-interval DURATION` runs the same
  sweep on that clock for as long as the server runs, holding the store's write
  lock so it can never see a commit half done, and stopping before the store
  closes. That makes cleanup a flag in the deployment instead of a cron job or a
  host systemd timer; it is off unless asked for, and its cutoff is 24 hours.
- **Agent delivery and thread IDs.** `CANVI_THREAD_ID` takes precedence over
  `T3CODE_THREAD_ID`, so a harness that already names its thread can pass it
  through. Thread names may carry `%` and run to 256 characters, which is what a
  delegated T3 thread's percent-encoded id needs. `canvi node --deliver-cmd
  PATH` (or `CANVI_DELIVER_CMD`) delivers a comment through a command of your
  own, run directly and never through a shell; the default stays `t3 thread send
  <thread> -`.
- **Deployment assets and CI.** A [Dockerfile](Dockerfile) and
  [`deploy/`](deploy/) (compose file, Caddy snippet, guide) for running the
  server in a container behind a reverse proxy, and
  [`.github/workflows/ci.yml`](.github/workflows/ci.yml), which runs `go vet`,
  `go test` and a `docker build` on every push to `main` and every pull request.
- **`--replace` on a typed artifact.** Publishing a whole download back with
  `keep=0` no longer drops an unchanged `project/` file: only files the type
  itself owns are skipped when they did not change, since they arrive from the
  type's layer rather than from the version. Writing a type-owned file with
  different content is still refused with 400.
- **Go unit tests.** [`canvi/server_test.go`](canvi/server_test.go) and
  [`canvi/store_test.go`](canvi/store_test.go) add 21 unit tests to the 60
  end-to-end ones: they cover the names a thread may carry, a store that closes
  its streams before it shuts, the GC sweep and its cutoff, the reverse-proxy
  identity header, `--replace` on a typed artifact, and the machine list and chat
  rail behind that header.

### Mobile and the PWA

- **Safe-area insets and `100dvh`.** `viewport-fit=cover` in every editor page,
  so a notch, a home indicator and a phone's shifting toolbars no longer cover
  the edge of a toolbar, the last row of a sheet or a composer.
- **On the home screen.** `/_/manifest.webmanifest` and `/_/icon.svg` let a phone
  keep Canvi as a standalone app with the right theme colour, and the icon
  replaced a blank `data:` favicon.
- **A one-row mobile top bar**, with **Save**, **Move** and **Export** as
  expandable popovers inside the `...` menu rather than a bar that scrolls
  sideways.
- **One drawer or one sheet at a time.** The sidebar drawer and the
  Chat/Comments bottom sheet replace each other, and the scrim starts below the
  top bar so the bar stays reachable. A tap on the scrim, or `Escape`, closes
  whichever is open, and a dialog keeps its own `Escape`.
- **Orientation and resize keep up.** Turning the phone, or resizing the window,
  redraws the rail and re-fits the sidebar.
- **Commenting stays non-blocking.** "Point at something" on a phone no longer
  takes over the page.
- **A sticky Chat header and composer**, with safe-area padding at the bottom, so
  the field is still there on a long conversation.
- **No iOS Safari auto-zoom.** Every field is at least `16px`, which is the only
  way Safari stops zooming in on focus.
- **An unread badge on `...`**, so a reply that arrives while the sheet is shut
  is not missed.
- **Dialogs fit a 360px screen**, buttons and all.

### Slides and the design canvas: navigation and reliability

- **Geometry that cannot go `NaN`.** `fit()`, `layout()` and `zoomBy()` are
  defensive about a missing or malformed number, and the old form of a `notes`
  entry (a bare object) is recovered rather than drawn from as `undefined`. One
  bad value used to leave a canvas blank and unrecoverable until reload.
- **A stepper on a wide screen too.** `‹ 1 / N ›` steps through artboards and
  slides on desktop as well as on a phone, the number opens a jump list of every
  artboard by number and title (clamped to the viewport, so the bar's own sideways
  scrolling cannot clip it), and `←`/`→`/`PageUp`/`PageDown` step with `0` for
  Fit.
- **Panning that feels like paper.** `Shift+wheel` pans sideways, and `Space+drag`
  or the middle button grabs the canvas from anywhere in it, artboards included.
- **A drag always ends.** Pointer capture with `cancel`, `blur` and `buttons`
  guards, plus `user-select: none` while panning or dragging, so a pan across a
  deck no longer paints its text blue, and no drag is left stuck when the pointer
  leaves the window or the button is released elsewhere.
- **Zoom where the cursor is.** `Ctrl+wheel` pivots on the pointer rather than on
  the origin of the canvas.
- **Undo that goes both ways.** Redo on `Ctrl+Shift+Z` or `Ctrl+Y`, and undo
  capped at 50 steps so a long session cannot grow without bound.
- **Cheap to leave open.** The selection outline is drawn on demand instead of a
  sixty-times-a-second animation frame, and a pan is a transform rather than a
  full redraw.
- **Two ways out of losing work.** A `beforeunload` guard when edits are unsaved,
  and an upload that reports what failed instead of appearing to have worked.

### Sheet, Whiteboard, Doc and the shell

**Sheet**

- Type directly in a cell: it is `contenteditable="plaintext-only"`, so what
  arrives is text and never markup.
- Column headers stay pinned below `#tools` and follow the page's real height.
- A drag paints the sheet's own range with pointer capture, and the browser's
  native blue text selection is suppressed, so a range is a range and not a
  highlight.
- `#fx` reverts on `Escape` and commits on blur, which is how a formula bar is
  supposed to behave.
- CSV downloads reliably, and an imported CSV is validated first and says what it
  kept or refused.

**Whiteboard**

- Drags and pans use pointer capture with `cancel`, `blur` and `buttons` guards,
  so a shape cannot be left following a pointer nobody is holding.
- `Ctrl+wheel` zooms on the cursor, and `fit()`/`zoomBy()` keep every number
  finite.
- A `ResizeObserver` redraws on a real size change, `Shift+wheel` pans sideways,
  `Space+drag` or the middle button pans, and `Backspace` inside an input or a
  select stays the browser's.

**Doc**

- An upload shows its status, and a failed write leaves no broken media behind.
- A revert that changes nothing says so, instead of leaving "Unsaved changes" up.
- A save that keeps colliding gives up after five attempts and keeps the writing,
  rather than looping forever.
- `selectedMedia` is cleared when a remote pull replaces the document, so the next
  action cannot address media that is no longer there.
- A `beforeunload` guard covers unsaved edits, and the `/` menu is clamped to the
  viewport.

**The shell**

- A live redraw keeps what is being typed: the Chat composer, Comment drafts and
  every Reply input keep their text, their focus and their caret across an SSE
  event.
- Chat scrolls to the bottom as it fills, unless the reader has scrolled up.
- A form cannot be sent twice: the button says `Sending…` until the answer comes
  back.
- `Ctrl/⌘+Enter` sends a comment; `Enter` sends a reply.
- A redraw waits while a menu or a select is open, instead of closing it under
  the pointer, and flushes when it is free again.
- `copyText()` falls back where the clipboard API is not there, and a button says
  `Copied` only when it did.
- The sidebar keeps its scroll position and the Share field keeps its value
  across a redraw.
- A rename or a share that fails says so, instead of looking like it worked.

### What is intentionally untouched

- **No external dependencies.** [`canvi/go.mod`](canvi/go.mod) is still the
  standard library only, on Go 1.25.
- **The same data on disk.** The store is unchanged — `key`, `blobs/`,
  `events.jsonl` and `a/` in the data folder, in the same layout — so this fork is
  a drop-in replacement for an upstream install in either direction, with no
  migration and nothing to convert.
- **The same default command line and API.** Every flag and environment variable
  this fork adds is opt-in, and with none of them set the command line, the HTTP
  API and the delivery path are upstream's.
- **Upstream files, byte for byte.** `.github/workflows/release.yml`,
  `deploy.sh`, `canvi/chat.go`, `canvi/export.go`, `canvi/site.go`,
  `canvi/backup.go`, `canvi/skills/canvi/SKILL.md` and `canvi/web/kit.css` are
  untouched, which is what keeps a merge with `upstream/main` small.
- **The two files that only change where they download from.** `install.sh` sets
  `REPO=${CANVI_REPO:-0xVirlx/canvi}` rather than upstream's repository, so the
  script in this fork installs this fork's releases, and `CANVI_REPO` points it
  back at any other. `canvi/skills/canvi-deploy/SKILL.md`, which `canvi skill
  deploy` prints, names the same fork in its two `install.sh` addresses. Those
  lines, and nothing else in either file, differ from `upstream/main`.
- **Where the changes are.** `canvi/server.go`, `canvi/cli.go`, `canvi/store.go`,
  `canvi/web/{shell.js, style.css, index.html, manifest.webmanifest, icon.svg}`,
  `canvi/types/{design, sheet, whiteboard, doc}/`, `deploy/`, `Dockerfile` and
  `.github/workflows/ci.yml`, plus the two `*_test.go` files. A conflict, when one
  comes, will be in one of those.
