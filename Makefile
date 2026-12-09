#
# Makefile for wsfn, a Go package and three command line tools (webserver,
# webaccess and webtzconv).
#
# Everyday targets:   build, test, test-browser, test-release, check, install, uninstall, clean
# Release targets:    generate, check-release, release, dist (see "Releasing" below)
#
# A plain `make`, `make build`, `make test` and `make install` need only git,
# make, go and pandoc. `cmt` is run only by `make generate` and by
# `make release`, never by the everyday targets, so a fresh clone builds with
# the committed version.go, CITATION.cff and installers.
#
PROJECT = wsfn

GIT_GROUP = caltechlibrary

PROGRAMS = webserver webaccess webtzconv

# version.go is left out: it has a rule (cmt, under generate), and listing it
# here would make every build run cmt through that rule.
PACKAGE = $(shell ls -1 *.go | grep -v 'version.go')

MAN_PAGES = $(shell ls -1 docs/*.1.md 2>/dev/null | sed -E 's|^docs/||; s/\.1.md/.1/g')

VERSION = $(shell grep '"version":' codemeta.json | cut -d\"  -f 4)

RELEASE_HASH = $(shell git log --pretty=format:'%h' -n 1)

BRANCH = $(shell git branch | grep '* ' | cut -d\  -f 2)

OS = $(shell uname)

PREFIX = $(HOME)

ifneq ($(prefix),)
	PREFIX = $(prefix)
endif

EXT =
ifeq ($(OS), Windows)
	EXT = .exe
endif

# One entry per release platform: name:GOOS:GOARCH
PLATFORMS = Linux-x86_64:linux:amd64 Linux-aarch64:linux:arm64 \
	macOS-x86_64:darwin:amd64 macOS-arm64:darwin:arm64 \
	Windows-x86_64:windows:amd64 Windows-arm64:windows:arm64

build: $(PROGRAMS)
	@$(MAKE) man

# Building a program also writes its manual page (the program's own -help
# output) into docs/, which is where the documentation site is built from.
# It also writes one page per help topic, docs/NAME-TOPIC.1.md, from
# "NAME -help topics" and "NAME -help TOPIC". The old topic pages are removed
# first, so a renamed or removed topic does not leave a page behind; a program
# that cannot list its topics stops the build. man is a sub-make so that it
# sees the pages written here: MAN_PAGES is read when the Makefile is read.
$(PROGRAMS): $(PACKAGE)
	@mkdir -p bin
	go build -o "bin/$@$(EXT)" ./cmd/$@
	@mkdir -p docs
	@./bin/$@$(EXT) -help >docs/$@.1.md
	@TOPICS=$$(./bin/$@$(EXT) -help topics) || exit 1; \
	rm -f docs/$@-*.1.md; \
	for TOPIC in $$(echo "$$TOPICS" | grep -v '^#' | awk '{print $$1}'); do \
		./bin/$@$(EXT) -help $$TOPIC >docs/$@-$$TOPIC.1.md || exit 1; \
	done

# man renders each docs/NAME.1.md into man/man1/NAME.1.
man: $(MAN_PAGES)

$(MAN_PAGES): .FORCE
	@mkdir -p man/man1
	pandoc docs/$@.md --from markdown --to man -s >man/man1/$@

# test runs offline: vet, then the Go tests. Nothing here needs the network
# beyond the loopback interface.
test: .FORCE
	go vet ./...
	go test ./...

# test-browser loads a page from one origin in real browsers and checks what
# it can read from wsfn servers with different CORS policies (browsercheck_test.go).
# It is not part of `make test`: it needs the browsers installed. Chrome and
# Firefox run headless in a throwaway profile. Safari has no headless mode and
# opens a visible tab, so it is opt-in:
#   make test-browser BROWSERS=chrome,firefox,safari
BROWSERS = chrome,firefox

test-browser: .FORCE
	BROWSER_CHECK="$(BROWSERS)" go test -tags browsercheck -run BrowserCORS -v .

# test-release runs the tests of release.bash, and of release.ps1 when pwsh is
# installed. They use throwaway repositories and a stub gh, so nothing reaches
# GitHub.
test-release: .FORCE
	./check_release_test.bash
	./release_test.bash
	@if command -v pwsh >/dev/null 2>&1; then RELEASE_IMPL=ps1 ./release_test.bash; else echo "pwsh not found: release.ps1 not tested"; fi

# check vets the code and lists, without changing them, files gofmt would
# reformat. Existing files are not reformatted as a side effect of other work.
check: .FORCE
	go vet ./...
	@UNFORMATTED="$$(gofmt -l . )"; if [ -n "$$UNFORMATTED" ]; then echo "not gofmt-formatted (left as is):"; echo "$$UNFORMATTED"; fi

# NOTE: on macOS you must use "mv" instead of "cp" to avoid problems
install: build .FORCE
	@if [ ! -d $(PREFIX)/bin ]; then mkdir -p $(PREFIX)/bin; fi
	@echo "Installing programs in $(PREFIX)/bin"
	@for FNAME in $(PROGRAMS); do if [ -f ./bin/$$FNAME$(EXT) ]; then mv -v ./bin/$$FNAME$(EXT) $(PREFIX)/bin/$$FNAME$(EXT); fi; done
	@echo ""
	@echo "Make sure $(PREFIX)/bin is in your PATH"
	@echo ""
	@if [ ! -d $(PREFIX)/man/man1 ]; then mkdir -p $(PREFIX)/man/man1; fi
	@for MAN_PAGE in $(MAN_PAGES); do cp -v man/man1/$$MAN_PAGE $(PREFIX)/man/man1/;done
	@echo ""
	@echo "Make sure $(PREFIX)/man is in your MANPATH"
	@echo ""

uninstall: .FORCE
	@echo "Removing programs in $(PREFIX)/bin"
	-for FNAME in $(PROGRAMS); do if [ -f $(PREFIX)/bin/$$FNAME$(EXT) ]; then rm -v $(PREFIX)/bin/$$FNAME$(EXT); fi; done
	-for MAN_PAGE in $(MAN_PAGES); do if [ -f "$(PREFIX)/man/man1/$$MAN_PAGE" ]; then rm "$(PREFIX)/man/man1/$$MAN_PAGE"; fi; done

hash: .FORCE
	@git log --pretty=format:'%h' -n 1

# clean never removes version.go: it is committed, so that a fresh clone builds.
clean: .FORCE
	-if [ -d bin ]; then rm -fR bin; fi
	-if [ -d dist ]; then rm -fR dist; fi
	-if [ -d man ]; then rm -fR man; fi
	-if [ -d testout ]; then rm -fR testout; fi

status:
	git status

save:
	@git commit -am "$${msg:-Quick Save}"
	git push origin $(BRANCH)

refresh:
	git fetch origin
	git pull origin $(BRANCH)

#
# Releasing
#
# 1. Edit codemeta.json by hand: version, dateModified, datePublished (the
#    release day), releaseNotes (beginning "vX.Y.Z "), and the Go version.
#    Run `make generate build`, then commit and push.
# 2. make check-release  reads what a release is cut from and says what is not
#                      ready; it changes nothing (see check-release below).
#    make release      runs check-release first, then regenerates version.go,
#                      CITATION.cff and both installers
#                      from codemeta.json with cmt (the only place cmt runs
#                      besides an explicit `make generate`), rebuilds the
#                      programs and their manual pages from that version.go,
#                      runs the tests, builds one zip per platform in dist/ and
#                      runs release-check, which stops here if anything does
#                      not carry the version and the hash of the commit, or a
#                      zip lacks one of the programs.
# 3. ./release.bash    refuses if anything beyond those files is uncommitted,
#                      asks for confirmation, commits and pushes the regenerated
#                      files ("prep for vX.Y.Z"), and creates the DRAFT GitHub
#                      release from dist/*.zip. Publish the draft from the
#                      repository's releases page (or with gh release edit).
#
# Run `make test-release` after changing release.bash, release.ps1 or
# release_test.bash. Those three files are the same in every repository that
# follows this practice; change them in irdmtools and copy them, so they stay
# testable against one release_test.bash.
#

# generate runs cmt over codemeta.json. Run it when the version or the
# metadata change; a plain `make` leaves the committed copies alone.
generate: version.go CITATION.cff installer.sh installer.ps1

version.go: .FORCE
	cmt codemeta.json version.go

CITATION.cff: .FORCE
	cmt codemeta.json CITATION.cff

installer.sh: .FORCE
	cmt codemeta.json installer.sh

installer.ps1: .FORCE
	cmt codemeta.json installer.ps1

# dist builds one zip per platform in PLATFORMS, starting from an empty dist/.
# The zips carry the programs, their manual pages, README.md, INSTALL.md and
# the install notes; docs/ includes the per-topic pages.
dist: build .FORCE
	@rm -fR dist
	@mkdir -p dist
	@for ENTRY in $(PLATFORMS); do \
		NAME=$$(echo $$ENTRY | cut -d: -f1); GOOS=$$(echo $$ENTRY | cut -d: -f2); GOARCH=$$(echo $$ENTRY | cut -d: -f3); \
		SUFFIX=""; if [ "$$GOOS" = "windows" ]; then SUFFIX=".exe"; fi; \
		rm -fR dist/stage; mkdir -p dist/stage/bin; \
		for FNAME in $(PROGRAMS); do \
			env GOOS=$$GOOS GOARCH=$$GOARCH go build -o "dist/stage/bin/$${FNAME}$$SUFFIX" ./cmd/$$FNAME || exit 1; \
		done; \
		cp LICENSE codemeta.json CITATION.cff README.md INSTALL.md INSTALL_NOTES_macOS.md INSTALL_NOTES_Windows.md dist/stage/; \
		cp -R docs man dist/stage/; \
		(cd dist/stage && zip -qr ../$(PROJECT)-v$(VERSION)-$$NAME.zip .) || exit 1; \
		echo "dist/$(PROJECT)-v$(VERSION)-$$NAME.zip"; \
	done
	@rm -fR dist/stage

release-version: .FORCE
	@$(MAKE) -B generate

# check-go-version enforces the Go version policy: the minimum Go is the
# highest version the release is built with, and every file that states it
# agrees. It writes nothing. It fails when
#   - the go line of go.mod is lower than the Go in use (go env GOVERSION),
#   - the "Go >= " line of codemeta.json is not the go line of go.mod.
# A go line without a patch ("1.27") is read as 1.27.0. check-release runs it.
check-go-version: .FORCE
	@FAIL=0; \
	bad() { echo "check-go-version: $$1"; FAIL=1; }; \
	full() { case "$$1" in *.*.*) echo "$$1";; *) echo "$$1.0";; esac; }; \
	TC="$$(go env GOVERSION | sed 's/^go//')"; \
	case "$$TC" in [0-9]*.[0-9]*) ;; *) TC="";; esac; \
	case "$$TC" in *[!0-9.]*) TC="";; esac; \
	if [ -z "$$TC" ]; then bad "cannot read the Go version from go env GOVERSION (a release is built with a tagged Go)"; \
	else \
		TC="$$(full "$$TC")"; \
		GM="$$(full "$$(sed -n 's/^go \([0-9.]*\).*/\1/p' go.mod | head -1)")"; \
		LOW="$$(printf '%s\n%s\n' "$$GM" "$$TC" | sort -V | head -1)"; \
		[ "$$GM" = "$$TC" ] || [ "$$LOW" != "$$GM" ] || bad "go.mod says go $$GM, the Go in use is $$TC: the minimum is the highest version the release is built with"; \
		CM="$$(jq -r '[.softwareRequirements[]? | select(startswith("Go >= "))][0] // empty | sub("Go >= "; "")' codemeta.json)"; \
		[ -n "$$CM" ] || bad "codemeta.json has no \"Go >= \" line in softwareRequirements"; \
		[ -z "$$CM" ] || [ "$$(full "$$CM")" = "$$GM" ] || bad "codemeta.json says Go >= $$CM, go.mod says go $$GM"; \
	fi; \
	if [ $$FAIL -ne 0 ]; then exit 1; fi; \
	echo "check-go-version: Go $$GM is consistent"

# check-committed makes a release come from one known commit: it fails when
# tracked files have uncommitted changes, or when HEAD is not the tip of the
# branch on origin (unpushed, or behind). Untracked files (bin/, dist/, man/)
# are ignored, as git ignores them. It writes nothing.
check-committed: .FORCE
	@FAIL=0; \
	bad() { echo "check-committed: $$1"; FAIL=1; }; \
	DIRTY="$$(git status --porcelain --untracked-files=no)"; \
	[ -z "$$DIRTY" ] || { bad "tracked files have uncommitted changes (commit and push them):"; echo "$$DIRTY"; }; \
	REMOTE="$$(git ls-remote origin "refs/heads/$(BRANCH)" 2>/dev/null | cut -f1)"; \
	[ -n "$$REMOTE" ] || bad "cannot find branch $(BRANCH) on origin (push it)"; \
	[ -z "$$REMOTE" ] || [ "$$REMOTE" = "$$(git rev-parse HEAD)" ] || bad "HEAD is not the tip of origin/$(BRANCH) (push, or pull first)"; \
	if [ $$FAIL -ne 0 ]; then exit 1; fi; \
	echo "check-committed: $$(git rev-parse --short HEAD) is committed and pushed"

# check-release reads the files a release is cut from and fails when they
# disagree; it writes nothing. Run it before `make release` (the release target
# runs it first). Do the release preparation first: edit codemeta.json, run
# `make generate build`, commit and push. It fails when
#   - version.go, CITATION.cff, an installer or a manual page in docs/ carries a
#     version other than codemeta.json's, or CITATION.cff's date-released is not
#     datePublished (run `make generate build`),
#   - releaseNotes do not begin with v$(VERSION), or are the last tag's,
#   - dateModified and datePublished differ, or datePublished is not today, the
#     release day,
#   - v$(VERSION) is already tagged here or on origin (codemeta.json was not bumped),
#   - the Go version policy fails (check-go-version),
#   - the tree is not committed and pushed (check-committed).
# It does not compare the release hash: `make release` regenerates it, and
# release-check, which runs after dist, compares it.
check-release: .FORCE
	@FAIL=0; V="$(VERSION)"; TODAY="$$(date +%Y-%m-%d)"; \
	bad() { echo "check-release: $$1"; FAIL=1; }; \
	[ -n "$$V" ] || bad "codemeta.json has no version"; \
	GOV="$$(sed -n 's/^ *Version = "\(.*\)".*/\1/p' version.go | head -1)"; \
	[ "$$GOV" = "$$V" ] || bad "version.go has '$$GOV', codemeta.json has '$$V' (run make generate)"; \
	CFF="$$(sed -n 's/^version: *//p' CITATION.cff | head -1)"; \
	[ "$$CFF" = "$$V" ] || bad "CITATION.cff has '$$CFF', codemeta.json has '$$V' (run make generate)"; \
	DR="$$(sed -n 's/^date-released: *//p' CITATION.cff | head -1)"; \
	PUB="$$(jq -r '.datePublished // empty' codemeta.json)"; \
	MOD="$$(jq -r '.dateModified // empty' codemeta.json)"; \
	[ "$$DR" = "$$PUB" ] || bad "CITATION.cff date-released is '$$DR', datePublished is '$$PUB' (run make generate)"; \
	[ "$$MOD" = "$$PUB" ] || bad "codemeta.json dateModified ('$$MOD') and datePublished ('$$PUB') differ"; \
	[ "$$PUB" = "$$TODAY" ] || bad "datePublished is '$$PUB', today is '$$TODAY': set datePublished and dateModified to the release day"; \
	for F in installer.sh installer.ps1; do \
		[ -f "$$F" ] || continue; \
		IV="$$(grep -m1 'VERSION *= *"' "$$F" | sed 's/.*VERSION *= *"\([^"]*\)".*/\1/')"; \
		[ "$$IV" = "$$V" ] || bad "$$F has '$$IV', codemeta.json has '$$V' (run make generate)"; \
	done; \
	for F in docs/*.?.md; do \
		head -4 "$$F" | grep -qF "version $$V " || bad "$$F does not carry version $$V (run make build)"; \
	done; \
	if git rev-parse -q --verify "refs/tags/v$$V" >/dev/null; then bad "v$$V is already tagged here: codemeta.json was not bumped"; fi; \
	if git ls-remote --exit-code --tags origin "refs/tags/v$$V" >/dev/null 2>&1; then bad "v$$V is already tagged on origin: codemeta.json was not bumped"; fi; \
	NEW="$$(jq -r '.releaseNotes // empty' codemeta.json)"; \
	[ -n "$$NEW" ] || bad "codemeta.json has no releaseNotes"; \
	case "$$NEW" in "v$$V "*|"v$$V"$$'\n'*) ;; *) bad "codemeta.json releaseNotes do not begin with v$$V";; esac; \
	LAST="$$(git tag --list 'v*' --sort=-v:refname | head -1)"; \
	if [ -n "$$LAST" ] && [ "$$LAST" != "v$$V" ]; then \
		OLD="$$(git show "$$LAST:codemeta.json" 2>/dev/null | jq -r '.releaseNotes // empty')"; \
		[ "$$NEW" != "$$OLD" ] || bad "releaseNotes are the same as $$LAST's: write them for v$$V"; \
	fi; \
	$(MAKE) -s check-go-version || FAIL=1; \
	$(MAKE) -s check-committed || FAIL=1; \
	if [ $$FAIL -ne 0 ]; then echo "check-release: v$$V is NOT ready to release"; exit 1; fi; \
	echo "check-release: v$$V is consistent"

# test-check-release runs check_release_test.bash against this Makefile.
test-check-release: .FORCE
	./check_release_test.bash

# release-check stops the release unless version.go, the installers,
# CITATION.cff, the manual pages in docs/ and the zip files all carry the
# version in codemeta.json and the hash of the commit being released, and
# every zip carries every program.
release-check: .FORCE
	@HASH=$$(git log --pretty=format:%h -n 1); \
	if ! grep -q 'Version = "$(VERSION)"' version.go; then \
		echo "error: version.go does not carry version $(VERSION)" >&2; exit 1; fi; \
	if ! grep -q "ReleaseHash = \"$$HASH\"" version.go; then \
		echo "error: version.go does not carry hash $$HASH" >&2; exit 1; fi; \
	if ! grep -q '^version: $(VERSION)' CITATION.cff; then \
		echo "error: CITATION.cff does not carry version $(VERSION)" >&2; exit 1; fi; \
	for FNAME in installer.sh installer.ps1; do \
		if ! grep -q 'VERSION.*"$(VERSION)"' $$FNAME; then \
			echo "error: $$FNAME does not carry version $(VERSION)" >&2; exit 1; fi; \
	done; \
	for FNAME in docs/*.?.md; do \
		if ! head -4 $$FNAME | grep -q "version $(VERSION) $$HASH"; then \
			echo "error: $$FNAME does not carry version $(VERSION) $$HASH" >&2; exit 1; fi; \
	done; \
	COUNT=0; \
	for ENTRY in $(PLATFORMS); do \
		NAME=$$(echo $$ENTRY | cut -d: -f1); GOOS=$$(echo $$ENTRY | cut -d: -f2); ZIP=dist/$(PROJECT)-v$(VERSION)-$$NAME.zip; \
		SUFFIX=""; if [ "$$GOOS" = "windows" ]; then SUFFIX=".exe"; fi; \
		if [ ! -f $$ZIP ]; then echo "error: missing $$ZIP" >&2; exit 1; fi; \
		for FNAME in $(PROGRAMS); do \
			if ! unzip -Z1 $$ZIP | grep -qx "bin/$$FNAME$$SUFFIX"; then \
				echo "error: $$ZIP does not carry bin/$$FNAME$$SUFFIX" >&2; exit 1; fi; \
		done; \
		for PAGE in $$(unzip -Z1 $$ZIP 'docs/*.?.md'); do \
			if ! unzip -p $$ZIP $$PAGE | head -4 | grep -q "version $(VERSION) $$HASH"; then \
				echo "error: $$ZIP $$PAGE does not carry version $(VERSION) $$HASH" >&2; exit 1; fi; \
		done; \
		COUNT=$$((COUNT + 1)); \
	done; \
	echo "release-check: version.go, CITATION.cff, installers, docs/ and $$COUNT zip files carry $(VERSION) $$HASH"

# release: see "Releasing" above. It commits nothing; release.bash does that.
release: check-release clean release-version test dist release-check
	@printf "\nrelease-check passed. Now run: ./release.bash   (or ./release.bash --dry-run first)\n\n"

.FORCE:
