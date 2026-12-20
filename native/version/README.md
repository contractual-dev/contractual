# Contractual native CLI

Extract the archive for your operating system and architecture. Run `contractual --version` (on Windows, `contractual.exe --version`) to confirm the installed version and `contractual --help` for the available commands. Put the executable in a directory on your PATH for normal use.

The archive contains a standalone Go executable, native license and notice, and the full third-party license and notice bundle in `THIRD_PARTY_LICENSES.txt`. There is no Node.js, npm or Go runtime installation requirement.

Download an explicitly selected release from [GitHub Releases](https://github.com/contractual-dev/contractual/releases), along with its `checksums.txt` manifest. Check the archive SHA-256 digest against the manifest before extracting it. The manifest, archives and SPDX SBOMs also have GitHub artifact provenance attestations.

Beta versions use the `-beta.N` suffix. Stable releases are identified by a version without that suffix. See [release provenance verification](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations) for verification with the GitHub CLI.
