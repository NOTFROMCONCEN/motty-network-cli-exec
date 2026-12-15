#!/usr/bin/env bash
# forkrelease.sh — the Linux twin of tools/forkrelease.ps1.
#
# Builds, signs and optionally publishes this fork's release:
#   - bumps the version in viva.toml and internal/update/update.go,
#   - builds the Windows program once and packages both the NSIS installer
#     and the portable copy from those same bytes,
#   - builds the Linux archive,
#   - writes the signed latest.json the update feed reads,
#   - and — with --publish — commits the bump, pushes it and creates the
#     GitHub release with all four assets, then republishes the feed branch
#     and verifies what the CDN serves.
#
# Without --publish the working tree keeps the version bump and the script
# prints the publish steps; nothing is committed or pushed.
#
# The four assets are a fixed set: the installer, the portable copy, the
# Linux archive and the signed manifest. A build that cannot produce all
# four stops here instead of reaching users incomplete.
#
# Usage:
#   tools/forkrelease.sh 0.4.78.1
#   tools/forkrelease.sh 0.4.78.1 --notes ./release-notes.md --publish
#   tools/forkrelease.sh 0.4.78.1 --mirror-dir /srv/ftp/Motty_SSH
#
# Requirements: bash, git, curl; makensis (NSIS) for the installer; gh
# (authenticated) only for --publish. The signing key lives outside the
# repository — ../.tools/motty-fork-signing.key by default, shared with the
# Windows script.
set -euo pipefail

usage() { sed -n '2,30p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' >&2; }

die() { echo "forkrelease.sh: $*" >&2; exit 1; }
info() { echo "==> $*"; }
warn() { echo "WARNING: $*" >&2; }

# with-retry runs a command up to four times: github.com refuses or resets
# connections often enough that a release should not die on one bad moment.
with_retry() {
	local what=$1; shift
	local attempt
	for attempt in 1 2 3 4; do
		if [ "$attempt" -gt 1 ]; then
			warn "$what failed; retrying (attempt $attempt of 4)"
			sleep $((20 * attempt))
		fi
		if "$@"; then return 0; fi
	done
	die "$what failed after 4 attempts"
}

VERSION=""
BASE="0.4.80"
CODENAME="Genshin"
NOTES=""
KEY=""
BRANCH="feature/network-cli-exec"
GO=""
MIRROR=""
PUBLISH=0
FORK_REMOTE=""

while [ $# -gt 0 ]; do
	case $1 in
		--base)        BASE=$2; shift 2 ;;
		--codename)    CODENAME=$2; shift 2 ;;
		--notes)       NOTES=$2; shift 2 ;;
		--key)         KEY=$2; shift 2 ;;
		--branch)      BRANCH=$2; shift 2 ;;
		--go)          GO=$2; shift 2 ;;
		--mirror-dir)  MIRROR=$2; shift 2 ;;
		--fork-remote) FORK_REMOTE=$2; shift 2 ;;
		--publish)     PUBLISH=1; shift ;;
		-h|--help)     usage; exit 0 ;;
		--)            shift; break ;;
		-*)            die "unknown option $1 (see --help)" ;;
		*)             [ -n "$VERSION" ] && die "unexpected argument $1"; VERSION=$1; shift ;;
	esac
done
[ -n "$VERSION" ] || { usage; die "a version is required, for example 0.4.78.1"; }

# The machine-facing version is the upstream base plus a build counter, and
# the published name carries the base and the era's codename on top of it.
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] \
	|| die "version '$VERSION' must be four dot-separated numbers — the upstream base plus the build counter — for example 0.4.78.1"
[[ $BASE =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "base '$BASE' must be three dot-separated numbers"
[[ $VERSION == "$BASE."* ]] || die "version '$VERSION' must sit on base '$BASE': the first three numbers must agree"
PATCH=${VERSION##*.}
[ "$PATCH" -ge 1 ] 2>/dev/null || die "the build counter (the version's last number) must be at least 1"
TAG="v$BASE-netcli-build.$PATCH-$(echo "$CODENAME" | tr '[:upper:]' '[:lower:]')"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FORK_REPO="NOTFROMCONCEN/motty-network-cli-exec"

# The signing key must live outside the repository: one careless
# `git add -A` inside it would publish the private half.
[ -n "$KEY" ] || KEY="$(dirname "$REPO")/.tools/motty-fork-signing.key"
[ -f "$KEY" ] || die "no signing key at $KEY; run 'go run ./tools/forkrelease keygen -private <path>' once"
KEY_REAL="$(readlink -f "$KEY")"
case "$KEY_REAL/" in
	"$REPO/"*|"$REPO") die "the signing key must live outside the repository, not at $KEY" ;;
esac

# The build machine may have Go only beside the repository; the module proxy
# must serve goproxy.cn first — proxy.golang.org times out often enough to
# break a build mid-way.
if [ -z "$GO" ]; then
	if command -v go >/dev/null 2>&1; then GO=go
	elif [ -x "$(dirname "$REPO")/.tools/go/bin/go" ]; then GO="$(dirname "$REPO")/.tools/go/bin/go"
	else die "go was not found on PATH or beside the repository (.tools/go/bin/go)"
	fi
fi
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

# The fork remote is named `fork` on machines following the old convention
# and `origin` on clones that follow the recommended one; accept both, but
# never a remote that points at the upstream.
if [ -z "$FORK_REMOTE" ]; then
	if git -C "$REPO" remote get-url fork >/dev/null 2>&1; then
		FORK_REMOTE=fork
	elif [ "$(git -C "$REPO" remote get-url origin 2>/dev/null)" = "https://github.com/$FORK_REPO.git" ]; then
		FORK_REMOTE=origin
	else
		die "no fork remote found; pass --fork-remote with the name of the remote pointing at $FORK_REPO"
	fi
fi
case "$(git -C "$REPO" remote get-url "$FORK_REMOTE")" in
	*NOTFROMCONCEN*) : ;;
	*) die "remote '$FORK_REMOTE' does not point at $FORK_REPO — refusing" ;;
esac

# Untracked files (local notes, build output) do not go into a release, so
# they must not block one either.
DIRTY="$(git -C "$REPO" status --porcelain --untracked-files=no || true)"
if [ "$PUBLISH" -eq 1 ] && [ -n "$DIRTY" ]; then
	die "the working tree has uncommitted changes; commit or stash them before publishing"
fi

command -v curl >/dev/null 2>&1 || die "curl was not found on PATH"
command -v makensis >/dev/null 2>&1 \
	|| die "makensis (NSIS) was not found on PATH — the installer is one of the four mandatory assets; install it (e.g. 'brew install nsis') and rerun"
if [ "$PUBLISH" -eq 1 ]; then
	command -v gh >/dev/null 2>&1 || die "gh was not found on PATH — it creates the GitHub release; install it ('brew install gh') and authenticate with 'gh auth login'"
	gh auth status >/dev/null 2>&1 || die "gh is not authenticated; run 'gh auth login' first"
fi
[ -d "$REPO/../viva" ] || die "the sibling viva checkout is missing at $REPO/../viva (go.mod replaces github.com/vivaui/viva => ../viva)"

# The go build invocations use repo-relative paths (-C ., ../viva), so the
# rest of the script runs from the repository root.
cd "$REPO"

# The app reports its version from update.Current, and a test keeps it equal
# to viva.toml's, so both move together. Assert exactly one matching line
# first, so a second occurrence fails the release instead of being rewritten
# in silence.
bump_line() { # bump_line <file> <pattern> <replacement>
	local file=$1 pattern=$2 replacement=$3 count
	count=$(grep -cE "$pattern" "$file") || true
	[ "$count" -eq 1 ] || die "expected exactly one match for '$pattern' in $file, found $count"
	sed -i -E "s|$pattern|$replacement|" "$file"
	grep -qE "$replacement" "$file" || die "rewriting $file did not stick"
}
bump_line "viva.toml" \
	'^version[[:space:]]*=[[:space:]]*"[^"]+"' \
	"version = \"$VERSION\""
bump_line "internal/update/update.go" \
	'^const Current = "[^"]+"' \
	"const Current = \"$VERSION\""

info "packaging Motty $VERSION"

# The Windows program is built once and both the installer and the portable
# copy are packaged from those bytes, so a machine that takes the portable
# copy runs exactly what the installer would have written. The folder is
# reused between builds and the build overwrites the file in it, so there is
# nothing to clean out first — and no delete step for the environment's
# safe-delete policy to refuse.
WORK="$REPO/build/portable"
mkdir -p "$WORK"
PROGRAM="$WORK/motty.exe"
"$GO" run ../viva/cmd/viva build -C . --target windows --arch amd64 -o "$PROGRAM" \
	|| die "the windows build failed"

"$GO" run ../viva/cmd/viva package -C . --target windows --arch amd64 --format nsis --program "$PROGRAM" \
	|| die "the windows package failed"

# The portable copy: the same program beside a motty-data folder, which is
# what switches Motty to keeping its data next to itself. The archive is a
# function of the program and the commit time, so the same commit rebuilds
# the same bytes.
COMMIT_TIME="$(git show -s --format=%cI HEAD)"
[ -n "$COMMIT_TIME" ] || die "the commit time could not be read"
PORTABLE="$REPO/build/dist/motty-$VERSION-windows-amd64.zip"
"$GO" run ./tools/portablezip -program "$PROGRAM" -time "$COMMIT_TIME" -o "$PORTABLE" \
	|| die "the portable copy failed"

"$GO" run ../viva/cmd/viva package -C . --target linux --arch amd64 --format tar.gz \
	|| die "the linux package failed"

# The names are the machine-facing ones internal/update.StableName builds:
# the app picks its platform's file out of the manifest by these.
SETUP="$REPO/build/dist/motty-$VERSION-windows-amd64-setup.exe"
TARBALL="$REPO/build/dist/motty-$VERSION-linux-amd64.tar.gz"
[ -f "$SETUP" ]   || die "the installer was not written to $SETUP"
[ -f "$PORTABLE" ] || die "the portable copy was not written to $PORTABLE"
[ -f "$TARBALL" ] || die "the linux archive was not written to $TARBALL"

info "signing the manifest"
OUT="$REPO/build/dist/latest.json"
SIGN_ARGS=(run ./tools/forkrelease manifest -version "$VERSION" -base "$BASE" -codename "$CODENAME"
	-pkg "$SETUP" -pkg "$PORTABLE" -pkg "$TARBALL" -key "$KEY" -out "$OUT" -repo "$FORK_REPO")
if [ -n "$NOTES" ]; then SIGN_ARGS+=(-notes "$NOTES"); fi
"$GO" "${SIGN_ARGS[@]}" || die "signing the manifest failed"

# Every release carries the same set of assets; the check runs before
# anything is committed or pushed.
ASSETS=("$SETUP" "$PORTABLE" "$TARBALL" "$OUT")
MISSING=0
for f in "${ASSETS[@]}"; do [ -f "$f" ] || { warn "missing asset: $f"; MISSING=1; }; done
[ "$MISSING" -eq 0 ] || die "every release must carry the installer, the portable copy, the linux archive and the manifest"

echo
echo "built:"
for f in "${ASSETS[@]}"; do echo "  $f"; done

# copy_to_mirror puts the finished build where the FTP share serves it. The
# packages keep the names the update feed uses, so each version sits beside
# the previous ones; only the manifest is overwritten. A failure here is
# reported but does not fail the release: the assets are already published,
# and the copy can be repeated by hand.
copy_to_mirror() {
	if [ -z "$MIRROR" ]; then
		echo "==> mirror skipped: no directory configured (--mirror-dir)"
		return 0
	fi
	if mkdir -p "$MIRROR" 2>/dev/null && for f in "${ASSETS[@]}"; do cp -f "$f" "$MIRROR/"; done; then
		echo "==> mirrored to $MIRROR"
		for f in "${ASSETS[@]}"; do
			printf '    %s  %s B\n' "$(basename "$f")" "$(wc -c < "$MIRROR/$(basename "$f")" | tr -d ' ')"
		done
	else
		warn "the release was not mirrored to $MIRROR"
		warn "copy it by hand from build/dist, or rerun with --mirror-dir"
	fi
}

if [ "$PUBLISH" -eq 0 ]; then
	copy_to_mirror
	echo
	echo "to publish:"
	echo "  git add viva.toml internal/update/update.go"
	echo "  git commit -m 'chore(release): $TAG'"
	echo "  git push --force-with-lease $FORK_REMOTE $BRANCH"
	echo "  gh release create $TAG --repo $FORK_REPO --target $BRANCH --title 'Motty NetCLI $TAG' --notes-file <notes> \"$SETUP\" \"$PORTABLE\" \"$TARBALL\" \"$OUT\""
	exit 0
fi

info "committing the version bump"
git -C "$REPO" add -- viva.toml internal/update/update.go
if ! git -C "$REPO" diff --cached --quiet; then
	git -C "$REPO" commit -m "chore(release): $TAG" || die "git commit failed"
else
	echo "    the version bump is already committed"
fi

info "pushing to $FORK_REMOTE"
# The branch is rebased onto upstream regularly, so its history rewrites and
# only a lease-checked force push reaches the fork. Fetch first: the lease
# needs fresh remote-tracking refs.
git -C "$REPO" fetch "$FORK_REMOTE" --prune >/dev/null 2>&1 || true
with_retry "git push $FORK_REMOTE $BRANCH" \
	git -C "$REPO" push --force-with-lease "$FORK_REMOTE" "$BRANCH"

info "creating the release"
if gh release view "$TAG" --repo "$FORK_REPO" >/dev/null 2>&1; then
	# A release left behind by a failed attempt is completed, not duplicated:
	# the assets go over the existing ones.
	warn "release $TAG already exists; uploading the assets over it"
	with_retry "gh release upload $TAG" \
		gh release upload "$TAG" --repo "$FORK_REPO" --clobber "$SETUP" "$PORTABLE" "$TARBALL" "$OUT"
else
	CREATE_ARGS=(release create "$TAG" --repo "$FORK_REPO" --target "$BRANCH" --title "Motty NetCLI $TAG")
	if [ -n "$NOTES" ]; then CREATE_ARGS+=(--notes-file "$NOTES"); else CREATE_ARGS+=(--generate-notes); fi
	CREATE_ARGS+=("$SETUP" "$PORTABLE" "$TARBALL" "$OUT")
	with_retry "gh release create $TAG" gh "${CREATE_ARGS[@]}"
fi

# The manifest is mirrored on the feed branch — one branch, one file — so
# CDNs can serve it where github.com refuses connections. The branch is a
# parentless commit holding only latest.json, replaced wholesale each
# release. The tree is built through a temporary index so the entry name is
# byte-exact.
info "publishing the feed branch"
BLOB="$(git -C "$REPO" hash-object -w "$OUT")"
INDEX_FILE="$(mktemp)"
PREVIOUS_INDEX="${GIT_INDEX_FILE:-}"
trap 'rm -f "$INDEX_FILE"' EXIT
export GIT_INDEX_FILE="$INDEX_FILE"
git -C "$REPO" read-tree --empty || die "could not create the feed index"
git -C "$REPO" update-index --add --cacheinfo "100644,$BLOB,latest.json" || die "could not stage latest.json"
TREE="$(git -C "$REPO" write-tree)" || die "could not write the feed tree"
unset GIT_INDEX_FILE
[ -n "$TREE" ] || die "could not write the feed tree"
FEED_COMMIT="$(git -C "$REPO" commit-tree "$TREE" -m "feed: $TAG")" || die "could not create the feed commit"
with_retry "git push -f $FORK_REMOTE feed" \
	git -C "$REPO" push -f "$FORK_REMOTE" "${FEED_COMMIT}:refs/heads/feed"

info "verifying the feed"
# The feed branch is what the CDN mirrors serve; purge the CDN's copy, read
# the manifest back, and refuse to declare the release while the mirrors
# still serve something else.
FEED_URL="https://cdn.jsdelivr.net/gh/$FORK_REPO@feed/latest.json"
curl -fsS "https://purge.jsdelivr.net/gh/$FORK_REPO@feed/latest.json" >/dev/null 2>&1 || true
SERVED_OK=0
for attempt in 1 2 3 4 5; do
	[ "$attempt" -gt 1 ] && sleep 20
	if SERVED="$(curl -fsS "$FEED_URL" 2>/dev/null)" && [ -n "$SERVED" ]; then
		if printf '%s' "$SERVED" | grep -q "\"version\": *\"$VERSION\"" \
			&& printf '%s' "$SERVED" | grep -q "\"tag\": *\"$TAG\""; then
			SERVED_OK=1
			break
		fi
	fi
done
[ "$SERVED_OK" -eq 1 ] \
	|| die "the feed did not publish $TAG: $FEED_URL still serves something else; push the feed branch by hand or wait for the CDN"
echo "    $FEED_URL serves $TAG"

echo
echo "released $TAG"
echo "installed builds check for it when 设置 → 通用 → 启动时检查更新 is on."
copy_to_mirror
