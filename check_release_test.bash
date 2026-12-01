#!/bin/bash
#
# Tests for the Makefile's check-release, check-go-version and check-committed
# targets. Each case copies the Makefile into a throwaway git repository with a
# bare remote, a consistent release (codemeta.json, version.go, CITATION.cff,
# both installers, a manual page, go.mod), runs the target, and breaks one thing
# at a time. Nothing here touches the real repository or the network.
#
#   ./check_release_test.bash        (needs bash, git, jq, make, go)
#   make test-check-release
#
set -u

HERE="$(cd "$(dirname "$0")" && pwd)"
PASS=0
FAIL=0
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
TODAY="$(date +%Y-%m-%d)"
GOV="$(go env GOVERSION | sed 's/^go//')"

# new_repo makes $ROOT/<name>/work: a release of version 1.2.3, consistent,
# committed and pushed, last tag v1.2.2. It prints the work directory.
new_repo() {
	local base="$ROOT/$1"
	mkdir -p "$base"
	git init -q --bare "$base/remote.git"
	git clone -q "$base/remote.git" "$base/work" 2>/dev/null
	(
		cd "$base/work" || exit 1
		git config user.email test@example.edu
		git config user.name Test
		git checkout -q -b main 2>/dev/null
		cp "$HERE/Makefile" .
		mkdir docs
		jq -n --arg v "$GOV" '{name:"demo", version:"1.2.2", releaseNotes:"v1.2.2 first", dateModified:"2026-01-01", datePublished:"2026-01-01", softwareRequirements:["Go >= \($v)"]}' >codemeta.json
		printf 'module demo\n\ngo %s\n' "$GOV" >go.mod
		printf 'package demo\n\nconst (\n    Version = "1.2.2"\n)\n' >version.go
		printf 'version: 1.2.2\ndate-released: 2026-01-01\n' >CITATION.cff
		printf 'VERSION="1.2.2"\n' >installer.sh
		printf '$VERSION = "1.2.2"\n' >installer.ps1
		printf '%% demo(1) demo user manual | version 1.2.2 abc1234\n' >docs/demo.1.md
		git add . && git commit -q -m old && git push -q -u origin main 2>/dev/null
		git tag v1.2.2 && git push -q origin v1.2.2 2>/dev/null
		# the release under test: version 1.2.3, released today
		jq --arg d "$TODAY" '.version="1.2.3" | .releaseNotes="v1.2.3 new things" | .dateModified=$d | .datePublished=$d' codemeta.json >c.tmp && mv c.tmp codemeta.json
		sed -i.bak 's/1\.2\.2/1.2.3/' version.go installer.sh installer.ps1 docs/demo.1.md && rm -f ./*.bak docs/*.bak
		printf 'version: 1.2.3\ndate-released: %s\n' "$TODAY" >CITATION.cff
		git add . && git commit -q -m release && git push -q origin main 2>/dev/null
	)
	echo "$base/work"
}

# expect NAME WORKDIR TARGET WANT_STATUS [WANT_TEXT]: run make -s TARGET in
# WORKDIR; the status must match, and the output must contain WANT_TEXT.
expect() {
	local name="$1" dir="$2" target="$3" want="$4" text="${5:-}" out status
	out="$(cd "$dir" && make -s "$target" 2>&1)"
	status=$?
	if [ "$status" -ne "$want" ]; then
		FAIL=$((FAIL + 1)); echo "FAIL $name: expected exit $want, got $status"; echo "$out" | sed 's/^/     /'; return
	fi
	if [ -n "$text" ] && ! printf '%s' "$out" | grep -qF -- "$text"; then
		FAIL=$((FAIL + 1)); echo "FAIL $name: output lacks \"$text\""; echo "$out" | sed 's/^/     /'; return
	fi
	PASS=$((PASS + 1)); echo "ok   $name"
}

# mutate NAME WANT_TEXT COMMAND...: a fresh repo, one break made by COMMAND
# (run in the work directory, committed and pushed unless NOCOMMIT is set), and
# check-release must fail with WANT_TEXT.
mutate() {
	local name="$1" text="$2"; shift 2
	local dir
	dir="$(new_repo "$name")"
	( cd "$dir" && "$@" )
	if [ -z "${NOCOMMIT:-}" ]; then
		( cd "$dir" && git add -A && { git commit -q -m mutate >/dev/null 2>&1 || true; } && git push -q origin main 2>/dev/null )
	fi
	expect "$name" "$dir" check-release 2 "$text"
}

# a consistent release passes, and writes nothing
D="$(new_repo ok)"
BEFORE="$(cd "$D" && git status --porcelain)"
expect "consistent release passes" "$D" check-release 0 "v1.2.3 is consistent"
[ "$(cd "$D" && git status --porcelain)" = "$BEFORE" ] && { PASS=$((PASS + 1)); echo "ok   check-release writes nothing"; } || { FAIL=$((FAIL + 1)); echo "FAIL check-release changed the tree"; }

# one thing wrong at a time
mutate "version.go behind"            "version.go has '1.2.2'"        sed -i.bak 's/1\.2\.3/1.2.2/' version.go
mutate "CITATION.cff behind"          "CITATION.cff has '1.2.2'"      sed -i.bak 's/^version: 1.2.3/version: 1.2.2/' CITATION.cff
mutate "CITATION date differs"        "date-released is '2026-01-01'" sed -i.bak 's/^date-released: .*/date-released: 2026-01-01/' CITATION.cff
mutate "installer.sh behind"          "installer.sh has '1.2.2'"      sed -i.bak 's/1\.2\.3/1.2.2/' installer.sh
mutate "installer.ps1 behind"         "installer.ps1 has '1.2.2'"     sed -i.bak 's/1\.2\.3/1.2.2/' installer.ps1
mutate "manual page behind"           "docs/demo.1.md does not carry version 1.2.3" sed -i.bak 's/1\.2\.3/1.2.2/' docs/demo.1.md
mutate "release notes not for this version" "do not begin with v1.2.3" sh -c "jq '.releaseNotes=\"v1.2.2 first\"' codemeta.json >c.tmp && mv c.tmp codemeta.json"
mutate "dates differ"                 "differ" sh -c "jq '.dateModified=\"2026-01-01\"' codemeta.json >c.tmp && mv c.tmp codemeta.json"
mutate "published on another day"     "datePublished is '2026-01-01'" sh -c "jq '.dateModified=\"2026-01-01\" | .datePublished=\"2026-01-01\"' codemeta.json >c.tmp && mv c.tmp codemeta.json; sed -i.bak 's/^date-released: .*/date-released: 2026-01-01/' CITATION.cff"
mutate "already tagged here"          "v1.2.3 is already tagged here" git tag v1.2.3
mutate "go.mod below the Go in use"   "go.mod says go"                sed -i.bak 's/^go .*/go 1.20.0/' go.mod
mutate "codemeta Go differs"          "codemeta.json says Go >="      sh -c "jq '.softwareRequirements=[\"Go >= 1.20.0\"]' codemeta.json >c.tmp && mv c.tmp codemeta.json"
mutate "codemeta has no Go line"      "no \"Go >= \" line"            sh -c "jq '.softwareRequirements=[]' codemeta.json >c.tmp && mv c.tmp codemeta.json"
NOCOMMIT=1 mutate "uncommitted change" "uncommitted changes"           sh -c "echo x >>README.md; git add README.md; git commit -q -m r; echo y >>README.md"
NOCOMMIT=1 mutate "unpushed commit"    "HEAD is not the tip of origin/main" sh -c "echo x >>README.md; git add README.md; git commit -q -m unpushed"

# the same release with the last tag's notes
D="$(new_repo samenotes)"
( cd "$D" && jq '.releaseNotes="v1.2.2 first"' codemeta.json >c.tmp && mv c.tmp codemeta.json && git commit -qam n && git push -q origin main 2>/dev/null )
expect "release notes begin with the wrong version" "$D" check-release 2 "do not begin with v1.2.3"

echo "passed: $PASS, failed: $FAIL"
[ "$FAIL" -eq 0 ]
