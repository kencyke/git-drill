# Security policy

## Reporting a vulnerability

Report a vulnerability privately through [GitHub's vulnerability reporting form](https://github.com/kencyke/git-drill/security/advisories/new), not in a public issue or pull request.

Say which version is affected (`git drill --version`), what an attacker can do, and how to reproduce it. You can expect a first answer within a week.

## Supported versions

Fixes are made on the latest release only.

## Checking a download

`scripts/install.sh` checks the archive it downloads against the release's `checksums.txt`. To check an archive downloaded by hand, run this in the directory that holds both files:

```sh
sha256sum --check --ignore-missing checksums.txt       # Linux
shasum -a 256 --check --ignore-missing checksums.txt   # macOS
```

The checksum shows that the download is complete and is the file the release holds. It does not show who published the release: `checksums.txt` comes from the same place as the archive.
