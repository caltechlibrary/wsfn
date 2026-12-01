
# Action Items

- [x] Drop the 32-bit Raspberry Pi build (`Linux-armv7l`, `GOARM=7`) from the Makefile and any release check (workspace DR-0018). Done 2026-12-01 with the Makefile move to the irdmtools template (wsfn/DR-0001). 64-bit Raspberry Pi OS stays covered by `Linux-aarch64`. Already-published releases are left as they are.
- [ ] Write the upgrade note in `codemeta.json`'s `releaseNotes` for the next release (required by DR-0014 and DR-0020, wsfn/DR-0001, wsfn/DR-0003): usage errors now exit 2, not 1; `webserver` exits 66, 73, 75, 77 or 78 where it exited 1; a POST to a static path is 405, not a file; `OPTIONS` is 204; **a `[cors]` section that used to be ignored is now enforced** (a page on an origin the file does not list can no longer read), a `[cors]` section with no origin is exit 78, and `StaticRouter` alone no longer answers any origin.
- [ ] Also for the upgrade note (wsfn/DR-0005, the header-encoding fixes; the original bug was COLD issue #85, `be4c33f`): a realm (`auth_name`) that is not printable ASCII is now exit 78 where it used to load; a CORS origin that is not ASCII is too (write the punycode form); `Content-Location` for a file name with non-ASCII characters or spaces is now percent-encoded; the reverse proxy forwards `%2F` as `%2F` and no longer turns it into `/`.
- [ ] Header encoding, not done: try RFC 7617's `charset="UTF-8"` on the Basic challenge so browsers encode non-ASCII passwords as UTF-8 (untested); and look in `dataset` at `datasetd`'s `X-Validation-Errors` header, which `FormatValidationErrors` builds from record content with no ASCII handling (not examined for this bug; its redirects use Go's `http.Redirect`, also not examined).
- [ ] Report undecoded keys when a configuration loads (BurntSushi/toml `MetaData.Undecoded()`, `json.Decoder.DisallowUnknownFields`): a misspelt key such as `methos` is silently dropped, which is how the CORS section went wrong unnoticed (wsfn/DR-0003).
- [ ] Release version for the next release is v0.1.1 (author, 2026-12-01); the upgrade note above is still needed.
- [x] `Content-Location` is exposed to every allowed origin by default (wsfn/DR-0004), because a cross-origin page cannot see it otherwise (Chrome 157, Firefox 161, Safari 27.2). Mention it in the upgrade note: every CORS response now carries `Access-Control-Expose-Headers`. Still to check: Safari after this change, the BonBon app and the in-browser demo.
- [x] `browsercheck_test.go` is kept and run by `make test-browser` (Chrome and Firefox headless; `BROWSERS=chrome,firefox,safari` adds Safari, which opens a visible tab). It is excluded from `make test` by its build tag. Mention it in the contributor notes when the docs are reviewed.
- [ ] Embedding in other Go programs and server-side WASM handlers: see "After v0.1.1" below. **None of it is for v0.1.1** (author, 2026-12-01).
- [ ] CORS: what Chrome ships for Local Network Access in late 2026 and what `webserver` on `localhost` should do about it; whether a reverse-proxied backend's own CORS headers should be removed when a policy is set; compare with the 2014 W3C text (design/cors_notes.md).
- [ ] Phase 5 of the conformance work, not done: move the site to `docs/` with a `docs.yml` calling `caltechlibrary/workflows` (as `cold` does), delete `static.yml`, `website.mak`, `website.ps1`, `page.tmpl`, the two Lua filters, `css/`, `assets/` and the ~20 committed `.html` files (workspace DR-0010). Until then a site built by `website.mak` does not show the two manual pages, which now live in `docs/`.
- [ ] `webserver.3.md` is a hand-written library overview with no version line, so it stays at the root; decide whether it becomes a docs page or goes.
- [ ] Give the programs a `-help topics` listing so the build can write a page per topic into `docs/`, as `irdmtools` does.
- [ ] Run `./release.bash --dry-run` and a full `make release` once, from a clean committed tree, since neither was run when the Makefile was changed. `release-check` correctly refuses until `make generate` has run against the commit.
- [ ] `webserver start` still lets `-quiet` do nothing: the flag is accepted and ignored in both programs.
- [ ] **Found in the help text pass (2026-12-01), checked against the running program, not decided:**
  - **The `sha512` password method stores the password in the clear.** `UpdateAccess` calls `h.Sum([]byte(password))` on a hash that was never written to, which appends the hash of nothing to the password. Measured: the stored key is 92 bytes and starts with the plaintext password; login still works. `md5` ignores the salt. Fix or remove both; the help says not to use them.
  - **`[redirects]` and `redirects_csv` do nothing.** `RedirectRouter` and its helpers exist, but `Run()` never uses them. A configured `/old/` to `/sub/` returned 404. The `redirects` help topic documents a working feature.
  - **`[content_types]` does nothing** (`.xml` configured as `application/x-probe-xml` was served as `application/xml`). Same as the gap in "After v0.1.1" below, but the help and the `init` template advertise it, so it is a broken feature, not only an embedding gap.
  - **The documented defaults for `[http]` and `[https]` (`localhost`, 8000, 8443) are not implemented.** `[http]` with a host and no port exits 69 ("missing port in address"; it should be a configuration error, 78); with a port and no host it listens on **all interfaces**, not localhost; an empty `[http]` binds port 80. `init` writes both values explicitly, so only hand-written files hit it.
  - **`.json.gz` and `.js.gz` are sent as `application/gzip` with `Content-Encoding: gzip`**, not as the type of the file inside, so a `<script src="x.js.gz">` would not run. The help now says what it does; the type should probably be the inner one.
  - **`webserver init` with no name writes `webservice.toml`, but `start` only auto-loads `webserver.toml` or `webserver.json`.** The help now always gives an explicit name.
  - **Eight help constants in `helptext.go` are used by nothing** (`WsfnMainHelp`, `ReverseProxyTopicHelp`, `StaticServingTopicHelp`, `AuthenticationTopicHelp`, `CorsTopicHelp`, `RedirectsTopicHelp`, `TlsTopicHelp`, `ConfigurationTopicHelp`: lines 27 to 1694, almost half the file). They are an older duplicate set that drifted. They are exported, so deleting them is an API change; decision needed.
- [ ] `ioutil` is deprecated throughout `wsfn.go` and `cmd/webserver`; `golang.org/x/crypto/ssh/terminal` is deprecated for `golang.org/x/term` (already in `go.sum`). Do them in their own commit, per the no-incidental-reformat rule.

+ [ ] `.mjs` files need to be served as "text/javascript" per https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Modules

## After v0.1.1: embedding in other Go programs, and extensibility

Decided 2026-12-01 (author): not for v0.1.1. The findings, with the evidence and the
open questions, are in the project notes:
`agents/projects/wsfn/notes/20261201-embedding-and-extensibility.md`.

Came from asking how much `wsfn` would need to support for `datasetd` to adopt it.
`datasetd` does **not** use `wsfn` today (not in `dataset`'s `go.mod` or its history,
nor in any other repository in the workspace). It has its own `WebService()` of about
twelve lines and a forked copy of an older `staticRouter` that sends
`Access-Control-Allow-Origin: *` only on `.js` and `.ts` files, so its JSON API has no
CORS at all. Four gaps, in order of importance:

- [ ] **Mount application handlers.** `Run()` builds a fixed chain, so an embedding program's own routes (`datasetd`'s `/api/`) have nowhere to go. Add a prefix-to-handler map mounted inside the chain, with tests.
- [ ] **A "no static content" option.** `Run()` serves the **working directory** when `DocRoot` is empty. A program that embeds the package and serves no static files would publish its working directory. This is the exposure to avoid.
- [ ] **Per-route CORS, and a way to turn it off.** The default (no `[cors]` section) is `*` for everything `wsfn` serves; on an unauthenticated API that lets any web page read responses from a browser that can reach the server. Recommended: each mounted handler carries its own optional policy, defaulting to none, and the service policy applies only to what `wsfn` serves itself. Alternative: path exclusions on the one policy. Undecided.
- [ ] **Apply `ContentTypes`.** The `[content_types]` field loads and is never used, the same class of bug the `[cors]` section had. `datasetd` needs `.ts`, `.js` and a `Referrer-Policy` header. This is an existing bug whatever happens with `datasetd`.
- [ ] `yaml:` tags on `CORSPolicy`, so a program with YAML settings (`datasetd` uses `gopkg.in/yaml.v3`) can embed a `cors:` section.
- [ ] A way to reach the `*http.Server`, or a `Shutdown(ctx)`, for a graceful stop. Optional; `datasetd` does not stop its listener gracefully today either.
- [ ] Whether `datasetd` adopts `wsfn`'s router and policy is a `dataset` decision: it needs a decision record there before any change. Things that would change for its users: log line format, a 405 for a `POST` to a static path, Markdown negotiation on `htdocs`. No CORS on the API must stay the default.
- [ ] **Server-side WASM modules as handlers** (author's idea, 2026-12-01). Lets `wsfn`'s own server be extensible without recompiling and be more than a demonstration and a static file server, and lets an embedding program add handlers by configuration. It builds on the three gaps above: a WASM handler is one more `http.Handler` mounted at a prefix, with its own CORS policy and limits, so do those first for native handlers. Write a design brief and a decision record first. Settle: the handler interface (our own small request-in, response-out contract versus the WASI HTTP direction; BonBon's closed-box page handlers are a useful model: no files, no network, a time limit); the runtime, which is a third-party dependency (needs discussion; the standard library compiles to WASM but cannot run it) and should live in its own package or module so static-only programs do not carry it; per-request instance or a pool; memory and time limits and what a trap becomes under workspace DR-0020 (500 or 502); what a handler may read; hot reload; how modules are named in the configuration. Nothing about runtimes or WASI was checked yet.

## Questions

+ Should LoadWebService overwrite .Access always be overwritten with .AccessFile's contents?
+ Should DumpWebService save .Access if .AccessFile is set?

- [ ] Add a `content_signals` setting to the web service config. When set, serve `/robots.txt` with a `Content-signal:` line (`search`, `ai-input`, `ai-train`, optional `use`) added to the docroot's robots.txt, or generated if there is none. See https://developers.cloudflare.com/bots/additional-configurations/managed-robots-txt/ and https://contentsignals.org/ (the latter not yet read).
- [ ] Verify the Markdown Web negotiation against a real BonBon, including a folder with `Content-Location` and the toc.opml arrows.
- [ ] Regenerate `helptext.go` and the HTML pages so `markdown-web.md` is included (not done when it was written).

## GitHub

- [x] issue #4 Add support for the Markdown Web (server side: text/markdown, Accept negotiation, `.well-known/toc.opml` and `bonbon.json`; see markdown-web.md). Awaiting commit and release; leave the issue open until then.
      See https://github.com/scripting/BonBon/tree/main/docs 

      This repo documents the Markdown Web and the BonBon browser. I would like to update the web server that is part of wsfn repository to support the Markdown Web.

- [ ] issue #? Plan and add support for single sign-on, example Shibboleth and other SAML based SSO systems
