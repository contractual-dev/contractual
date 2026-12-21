# Install Contractual

Contractual is a standalone CLI. Its binary runs without Node.js, npm, Go or a language-specific package manager. All installation methods use the same immutable native release archives. Refer to the [installation page](https://contractual.dev/getting-started/installation/) for promoted versions and platform availability. The first native release must be published, verified and promoted before these public installation commands work.

## macOS (recommended) and Linux with Homebrew

```sh
brew install contractual-dev/tap/contractual
contractual --version
contractual --help
```

Homebrew selects and verifies the correct prebuilt archive for Apple Silicon, Intel macOS, Linux ARM64 or Linux AMD64. `brew upgrade contractual` updates the formula and `brew uninstall contractual` removes it. The default formula tracks the promoted beta until a stable release exists, then tracks stable. To select beta explicitly, uninstall the current formula and install `contractual-dev/tap/contractual-beta`. Switch back by uninstalling the beta formula and installing the default formula. `brew pin contractual` prevents Homebrew from upgrading an installed version. To install an exact older release, use the shell installer or a direct download.

## Linux (recommended) and macOS with the shell installer

```sh
curl -fsSL https://contractual.dev/install.sh | sh
```

The installer selects the promoted version, verifies the archive against the promoted SHA-256, and installs the executable into `$HOME/.local/bin`. It needs no sudo and does not change shell configuration. If that directory is missing from PATH, add it to the current shell with `export PATH="$HOME/.local/bin:$PATH"`. To keep the setting for future shells, add the same export to your own shell startup file.

Rerun the installer to upgrade or reinstall. Select a promoted channel or exact version with an argument. Replace `VERSION` with the version shown on the installation page (with or without its initial `v`).

```sh
curl -fsSL https://contractual.dev/install.sh | sh -s -- --beta
curl -fsSL https://contractual.dev/install.sh | sh -s -- --stable
curl -fsSL https://contractual.dev/install.sh | sh -s -- --version VERSION
curl -fsSL https://contractual.dev/install.sh | sh -s -- --install-dir "$HOME/my tools/bin"
```

To uninstall, remove the executable from the directory you selected. For the default location, run `rm "$HOME/.local/bin/contractual"`. Contract configuration, version registries, snapshots and changelogs in your projects are independent of the installed executable. The installer will preserve an existing executable if the download, checksum, extraction or version check fails.

## Direct downloads (macOS, Linux and Windows)

Select a promoted native version and platform on the [installation page](https://contractual.dev/getting-started/installation/). You can also visit its corresponding tag in [GitHub Releases](https://github.com/contractual-dev/contractual/releases). Download the archive and `checksums.txt`. Archive filenames use the version without the tag's `v` prefix.

| Platform | Archive |
|---|---|
| macOS Apple Silicon | `contractual_VERSION_darwin_arm64.tar.gz` |
| macOS Intel | `contractual_VERSION_darwin_amd64.tar.gz` |
| Linux ARM64 | `contractual_VERSION_linux_arm64.tar.gz` |
| Linux AMD64 | `contractual_VERSION_linux_amd64.tar.gz` |
| Windows ARM64 | `contractual_VERSION_windows_arm64.zip` |
| Windows AMD64 | `contractual_VERSION_windows_amd64.zip` |

The archives include the binary, license, notice and third-party license bundle. The release also includes a SHA-256 manifest and six SPDX SBOMs. Compare the selected archive with the corresponding checksum before extraction. Optionally verify its [immutable release and build provenance](RELEASING.md#artifacts) using the GitHub CLI.

### macOS and Linux

In the directory where you downloaded the files, substitute the selected filename for `ARCHIVE`. Verify that the checksum command succeeds before extracting.

```sh
ARCHIVE=contractual_VERSION_linux_amd64.tar.gz
# Linux
awk -v name="$ARCHIVE" '$2 == name' checksums.txt | sha256sum -c -
# macOS (use the corresponding darwin archive name)
awk -v name="$ARCHIVE" '$2 == name' checksums.txt | shasum -a 256 -c -
```

Once verified, extract it into a temporary directory and move the binary into your chosen directory. Retain the bundled notices.

```sh
mkdir -p "$HOME/.local/bin" contractual-extracted
tar -xzf "$ARCHIVE" -C contractual-extracted
install -m 755 contractual-extracted/contractual "$HOME/.local/bin/contractual"
export PATH="$HOME/.local/bin:$PATH"
contractual --version
contractual --help
```

### Windows (PowerShell)

Choose the ARM64 or AMD64 ZIP matching your machine. Replace `VERSION` and the architecture in the filename below. Run from the download directory.

```powershell
$archive = 'contractual_VERSION_windows_amd64.zip'
$entry = @(Get-Content checksums.txt | Where-Object { $_ -cmatch ('^[a-f0-9]{64}  ' + [regex]::Escape($archive) + '$') })
if ($entry.Count -ne 1) { throw 'Missing or ambiguous checksum' }
if ((Get-FileHash $archive -Algorithm SHA256).Hash.ToLowerInvariant() -cne $entry[0].Split(' ')[0]) { throw 'Checksum mismatch' }
$destination = Join-Path $HOME '.local\bin'
New-Item -ItemType Directory -Force $destination | Out-Null
Expand-Archive -LiteralPath $archive -DestinationPath contractual-extracted
Copy-Item contractual-extracted\contractual.exe $destination
$env:Path = "$destination;$env:Path"
contractual --version
contractual --help
```

Add the destination to your user PATH in Windows Environment Variables for future sessions. Upgrade by verifying and extracting a newer archive and replacing the executable. Uninstall by deleting `contractual.exe` from the install directory and optionally removing the directory's PATH entry if you no longer use it.

## Versions and troubleshooting

Stable versions are `X.Y.Z`, and beta versions are `X.Y.Z-beta.N`. The default channel follows stable once one is promoted. Explicit beta and pinned installs select versions recorded in the promoted distribution index. Historical npm tags, CI snapshots and unpublished drafts are excluded.

If the reported version differs from the version you installed, check which executable your shell resolves. On macOS/Linux, run `type -a contractual`. In PowerShell, run `Get-Command contractual -All`. A historical npm installation may take precedence over your native executable. If you no longer use it, remove it with its existing package manager (`npm uninstall -g @contractual/cli`), or adjust PATH to prioritize the native installation. On POSIX shells, start a new shell or run `hash -r` if supported after changing PATH.

After verifying `contractual --version` and `contractual --help`, run `contractual init` in your schema repository. The [quickstart](https://contractual.dev/getting-started/quickstart/) walks through the contract lifecycle.
