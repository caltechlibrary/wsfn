
# Action Items

- [ ] Drop the 32-bit Raspberry Pi build (`Linux-armv7l`, `GOARM=7`) from the Makefile and any release check the next time this module is worked on (workspace DR-0018, proposed 2026-10-26). 64-bit Raspberry Pi OS stays covered by `Linux-aarch64`. Already-published releases are left as they are.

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
