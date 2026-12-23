#!/bin/sh
# Installs git-drill from a GitHub release: the binary, the manual page and the
# shell completions, all under one prefix.
#
#   curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/kencyke/git-drill/main/scripts/install.sh | sh
#
# Environment:
#   GIT_DRILL_VERSION   release to install, such as v1.2.3. Default: the latest release.
#   GIT_DRILL_PREFIX    directory to install under. Default: $HOME/.local
#   GIT_DRILL_BASE_URL  URL of a directory that holds the archive and checksums.txt,
#                       used instead of the GitHub release. For testing a build
#                       before it is released.
#
# The manual page goes to <prefix>/share/man. man searches that directory
# without configuration when <prefix>/bin is on PATH, which makes
# "git drill --help" work.
set -eu

repository="kencyke/git-drill"

fail() {
    echo "install.sh: $*" >&2
    exit 1
}

# Prints the SHA-256 of a file in hex.
sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | cut -d ' ' -f 1
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | cut -d ' ' -f 1
    else
        fail "neither sha256sum nor shasum is installed; cannot verify the download"
    fi
}

# Downloads the URL $1 to the file $2.
download() {
    if [ -n "${GIT_DRILL_BASE_URL:-}" ]; then
        # The caller chose the URL, which may be a file:// one.
        curl -fsSL -o "$2" "$1"
    else
        # The checksum is downloaded from the same place as the archive, so
        # HTTPS is all that vouches for either: refuse any other protocol,
        # also when a redirect asks for it.
        curl --proto '=https' --tlsv1.2 -fsSL -o "$2" "$1"
    fi
}

main() {
    prefix="${GIT_DRILL_PREFIX:-$HOME/.local}"

    case "$(uname -s)" in
        Linux) os=linux ;;
        Darwin) os=darwin ;;
        *) fail "no build for this operating system: $(uname -s)" ;;
    esac
    case "$(uname -m)" in
        x86_64 | amd64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) fail "no build for this processor: $(uname -m)" ;;
    esac
    archive="git-drill_${os}_${arch}.tar.gz"

    if [ -n "${GIT_DRILL_BASE_URL:-}" ]; then
        base="${GIT_DRILL_BASE_URL}"
    elif [ -n "${GIT_DRILL_VERSION:-}" ]; then
        base="https://github.com/${repository}/releases/download/${GIT_DRILL_VERSION}"
    else
        base="https://github.com/${repository}/releases/latest/download"
    fi

    command -v curl >/dev/null 2>&1 || fail "curl is not installed"
    command -v tar >/dev/null 2>&1 || fail "tar is not installed"

    work="$(mktemp -d)"
    # $work is expanded when the trap runs: its value is never read as shell code.
    trap 'rm -rf "$work"' EXIT

    echo "Downloading ${base}/${archive}"
    download "${base}/${archive}" "${work}/${archive}" \
        || fail "download failed: ${base}/${archive}"
    download "${base}/checksums.txt" "${work}/checksums.txt" \
        || fail "download failed: ${base}/checksums.txt"

    expected="$(awk -v name="${archive}" '$2 == name { print $1 }' "${work}/checksums.txt")"
    [ -n "${expected}" ] || fail "checksums.txt has no entry for ${archive}"
    actual="$(sha256 "${work}/${archive}")"
    [ "${expected}" = "${actual}" ] \
        || fail "checksum of ${archive} is ${actual}, but checksums.txt says ${expected}"

    mkdir "${work}/files"
    tar -xzf "${work}/${archive}" -C "${work}/files"

    bash_dir="${prefix}/share/bash-completion/completions"
    zsh_dir="${prefix}/share/zsh/site-functions"
    fish_dir="${prefix}/share/fish/vendor_completions.d"
    mkdir -p "${prefix}/bin" "${prefix}/share/man/man1" "${bash_dir}" "${zsh_dir}" "${fish_dir}"

    install -m 0755 "${work}/files/git-drill" "${prefix}/bin/git-drill"
    install -m 0644 "${work}/files/man/man1/git-drill.1" "${prefix}/share/man/man1/git-drill.1"
    # git's bash completion loads the script for "git drill" by the file name git-drill.
    install -m 0644 "${work}/files/completions/git-drill.bash" "${bash_dir}/git-drill"
    install -m 0644 "${work}/files/completions/git-drill.zsh" "${zsh_dir}/_git-drill"
    install -m 0644 "${work}/files/completions/git-drill.fish" "${fish_dir}/git-drill.fish"

    echo "Installed $("${prefix}/bin/git-drill" --version) under ${prefix}"
    case ":${PATH}:" in
        *":${prefix}/bin:"*) ;;
        *) echo "Add ${prefix}/bin to PATH to run it as 'git drill'." ;;
    esac
    echo "zsh completes 'git drill' once ${zsh_dir} is in \$fpath."
}

# Called on the last line, so that a download cut short runs nothing.
main "$@"
