#!/bin/sh
# Checks what "make snapshot" built: the contents of the archive for this
# machine, and that scripts/install.sh installs a working git-drill from it.
#
# Usage: scripts/test-install.sh [<directory with the archives>]   (default: dist)
set -eu

dist="$(cd "${1:-dist}" && pwd)"

case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) echo "unsupported operating system" >&2; exit 1 ;;
esac
case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    *) arch=arm64 ;;
esac

work="$(mktemp -d)"
# shellcheck disable=SC2064  # expand $work now: it is the directory to remove
trap "rm -rf '$work'" EXIT

echo "== archive contents"
cat >"${work}/want" <<'LIST'
LICENSE
README.md
completions/git-drill.bash
completions/git-drill.fish
completions/git-drill.zsh
git-drill
man/man1/git-drill.1
LIST
tar -tzf "${dist}/git-drill_${os}_${arch}.tar.gz" | grep -v '/$' | sort >"${work}/got"
diff "${work}/want" "${work}/got"

echo "== install.sh"
prefix="${work}/prefix"
GIT_DRILL_BASE_URL="file://${dist}" GIT_DRILL_PREFIX="${prefix}" sh "$(dirname "$0")/install.sh"

echo "== the installed git-drill"
PATH="${prefix}/bin:${PATH}"
export PATH
git drill --version
# git answers --help with "man git-drill"; man finds the page next to the binary's prefix.
MANPAGER='cat' git drill --help | grep -F 'git-drill - extra git commands'
# The page names the same version as the binary.
version="$(git drill --version | cut -d ' ' -f 3)"
# The first line of the page is its title; roff writes a hyphen as "\-".
sed -n '1s/\\-/-/gp' "${prefix}/share/man/man1/git-drill.1" | grep -F -- "git-drill ${version}" >/dev/null \
    || { echo "the manual page does not carry version ${version}" >&2; exit 1; }
echo "ok"
