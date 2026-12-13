# Packaging

Wails v3 tasks in `build/` compile the frontend and desktop application, then create packages for each target OS.

## Commands (run on the target OS)

| Target | Command | Output |
|---|---|---|
| Debian/Ubuntu | `wails3 task linux:create:deb` | `bin/kitsunehw.deb` |
| Fedora/RHEL | `wails3 task linux:create:rpm` | `bin/kitsunehw.rpm` |
| Arch | `wails3 task linux:create:aur` | `bin/kitsunehw.pkg.tar.zst` |
| Windows | `wails3 task windows:package` | `bin/kitsunehw-<arch>-installer.exe` |
| macOS | `wails3 task darwin:package:dmg` | `bin/kitsunehw.dmg` |

Each `create:*` task depends on the platform `build` task, so it compiles the
desktop binary and the frontend first. To build once and emit all three Linux
formats, run `linux:build` and then `linux:generate:deb|rpm|aur` (this is what CI
does; the `create:*` wrappers would rebuild the binary per format). The Wails CLI
always writes `bin/<APP_NAME>.<format>`, so the package version is inside the
archive metadata (`dpkg-deb -I`, `rpm -qip`), not in the filename.

## Linux (.deb/.rpm/.pkg.tar.zst)

Config: `build/linux/nfpm/nfpm.yaml`; helper scripts in `build/linux/nfpm/scripts/`.

- Installs the binary to `/usr/bin/kitsunehw`, a 128x128 icon, and a `.desktop`
  entry from `build/linux/desktop` (tracked, not generated, so packaging never
  needs a pre-run of `generate:dotdesktop`).
- Depends on GTK4 + WebKitGTK 6.0: `libgtk-4-1`, `libwebkitgtk-6.0-4` (deb),
  `gtk4`, `webkitgtk6.0` (rpm), `gtk4`, `webkitgtk-6.0` (arch).
- `arch`, `version`, `release` come from `${GOARCH}` and the file. Keep `version`
  in sync with `build/config.yml` on release.
- `generate:deb|rpm|aur` set `GOARCH` from `ARCH` (defaults to host) because nfpm
  reads the architecture from the environment.

Local prerequisites: GTK4 + WebKitGTK 6.0 dev packages, Go 1.27, Node 22, and the
pinned `wails3`. Cross-building Linux from Windows/macOS goes through Docker
(`wails3 task setup:docker`, then the same tasks); the Docker image builds GTK.

## Windows (NSIS installer)

Config: `build/windows/nsis/project.nsi` + generated `wails_tools.nsh`.

- `windows:package` defaults to `FORMAT=nsis`; `FORMAT=msix` uses the MSIX path.
- `INSTALL_SCOPE=machine` (default, admin, `$PROGRAMFILES64`) or `user`
  (per-user, `$LOCALAPPDATA`, no UAC).
- The installer bundles the WebView2 bootstrapper and installs it only if absent.
- `project.nsi` defines `INFO_PROJECTNAME "kitsunehw"` so the artifact is
  `bin/kitsunehw-<arch>-installer.exe`, matching `windows:sign:installer`.

Local prerequisites: NSIS (`makensis` on PATH or `choco install nsis`), Go 1.27,
Node 22, `wails3`. The `windows:build` task emits `bin/kitsunehw.exe` plus the
icon/syso resource.

## macOS (.app + .dmg)

Config: `build/darwin/Taskfile.yml`, `Info.plist`, `Info.dev.plist`, `icons.icns`,
DMG background/icons under `build/darwin/`.

- `darwin:package` builds `bin/kitsunehw.app`; `darwin:package:dmg` then wraps it
  with `wails3 tool package --format dmg`.
- `darwin:build:universal` + `darwin:package:universal` produce a fat binary.
- Cross-building from Linux/Windows is possible (`build:docker`) but DMG creation
  and codesigning are macOS-only.
- Codesigning/notarization: `darwin:sign`, `darwin:sign:notarize` (needs a
  Developer ID in `wails3 setup`). CI here never signs.

## CI

`packaging.yml` runs on pushes to `main`, `v*` tags, matching pull requests, and manual dispatch.

| Job | Runner | Output |
|---|---|---|
| Linux amd64 | `ubuntu-24.04` | `.deb`, `.rpm`, `.pkg.tar.zst` |
| Linux arm64 | `ubuntu-24.04-arm` | `.deb`, `.rpm`, `.pkg.tar.zst` |
| Windows amd64/arm64 | `windows-latest` with Go cross-build | NSIS installer per architecture |
| macOS universal | `macos-15` | `.dmg` containing x86_64 + arm64 |

Each job validates architecture and package integrity before upload. Linux uses
`dpkg-deb`, `rpm`, and `zstd`; Windows checks PE machine type `0x8664` or
`0xAA64`; macOS checks both `lipo` architectures and runs `hdiutil verify`.

Windows arm64 is pure-Go cross-compilation. macOS builds both architectures on
one native runner, then merges them with the existing universal Taskfile.

The runner matrix targets this public repository; private forks must check their runner availability. `go.mod` pins Go 1.27 and Wails
`v3.0.0`; CI installs both explicitly. NSIS installs on Windows only when
`makensis` is absent.

On a `v*` tag push, the `release` job waits for all three platforms, renames the
Linux packages with their architecture (`kitsunehw_amd64.deb`,
`kitsunehw_arm64.rpm`, ...), and publishes them with the Windows installers and
`kitsunehw-universal.dmg` on the matching GitHub Release. Re-running the tag
replaces existing assets. Packages are never signed or notarized.

`ci.yml` runs frontend checks, native collector tests, and CLI smoke tests.
Runner results are not a substitute for testing on physical hardware.

## Signing (manual)

- Linux: `linux:sign:deb`, `linux:sign:rpm` (PGP key from `wails3 setup signing`).
- Windows: `windows:sign`, `windows:sign:installer` (Authenticode cert).
- macOS: `darwin:sign`, `darwin:sign:notarize` (Developer ID + notary profile).
