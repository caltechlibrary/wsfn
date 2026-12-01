
# Action Items

- [x] Drop the 32-bit Raspberry Pi build (`Linux-armv7l`, `GOARM=7`) from the Makefile and any release check (workspace DR-0018). Done 2026-12-01 with the Makefile move to the irdmtools template (wsfn/DR-0001). 64-bit Raspberry Pi OS stays covered by `Linux-aarch64`. Already-published releases are left as they are.
- [ ] Write the upgrade note in `codemeta.json`'s `releaseNotes` for the next release (required by DR-0014 and DR-0020, wsfn/DR-0001): usage errors now exit 2, not 1; `webserver` exits 66, 73, 75, 77 or 78 where it exited 1; a POST to a static path is 405, not a file; `OPTIONS` is 204.
- [ ] Phase 5 of the conformance work, not done: move the site to `docs/` with a `docs.yml` calling `caltechlibrary/workflows` (as `cold` does), delete `static.yml`, `website.mak`, `website.ps1`, `page.tmpl`, the two Lua filters, `css/`, `assets/` and the ~20 committed `.html` files (workspace DR-0010). Until then a site built by `website.mak` does not show the two manual pages, which now live in `docs/`.
- [ ] `webserver.3.md` is a hand-written library overview with no version line, so it stays at the root; decide whether it becomes a docs page or goes.
- [ ] Give the programs a `-help topics` listing so the build can write a page per topic into `docs/`, as `irdmtools` does.
- [ ] Run `./release.bash --dry-run` and a full `make release` once, from a clean committed tree, since neither was run when the Makefile was changed. `release-check` correctly refuses until `make generate` has run against the commit.
- [ ] `webserver start` still lets `-quiet` do nothing: the flag is accepted and ignored in both programs.
- [ ] `ioutil` is deprecated throughout `wsfn.go` and `cmd/webserver`; `golang.org/x/crypto/ssh/terminal` is deprecated for `golang.org/x/term` (already in `go.sum`). Do them in their own commit, per the no-incidental-reformat rule.

+ [ ] `.mjs` files need to be served as "text/javascript" per https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Modules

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
