# orOS Drive

Mirror chosen folders of your computer or phone into the encrypted [orOS](https://useoros.online) Vault, and later see the orOS disk as a drive. The Vault lives in your own Dropbox or on your own WebDAV server (Nextcloud, ownCloud, Synology, QNAP…), end-to-end encrypted: the cloud sees neither file names nor contents. Windows, Linux and Android. MIT, free forever.

**Status: all 7 waves.** The desktop app mirrors folders both ways between Windows or Linux and the Vault, and the orOS Android app mirrors phone folders (wave 4). orOS shows them in Files › orOS Drive and downloads a file only when you open it. The whole orOS disk can also appear as a folder: on Linux (wave 5), in Windows Explorer (wave 6), and on Android as "orOS" in the Files app (wave 5). Settings › "Space in Dropbox" (or your server) shows what the vault takes and removes content no file has used for 30 days (wave 7).

## The app

On Windows run `orOS-Drive-Setup-<version>.exe` (no administrator rights needed; it adds orOS Drive to the Start menu and, if you keep the box ticked, starts it when you sign in), or unzip the portable zip and start `orOS Drive.exe`. On Linux install the .deb (it adds orOS Drive to the menu) or run `orosdrive` from the tarball. The settings open in your browser:

1. **Sign in to the cloud orOS syncs with.** Dropbox: sign-in comes back to `http://localhost:47800/` (the address orOS Portable also uses, so close Portable for that moment). Your own server (orOS › Settings › Sync › WebDAV): "Sign in with Nextcloud" opens your server's page to approve orOS Drive, which then gets an app password of its own; for any other WebDAV server type its full WebDAV address, your user name and an app password. Use the same folder as orOS (default `/orOS`).
2. **Unlock the vault** with your orOS sync passphrase. It unwraps the vault key, which goes into the system keychain (Windows Credential Manager, the Secret Service on Linux). The passphrase itself is never stored. Without a keychain (a Linux server) the key is kept in a file only you can read, and the page says so.
3. **Add folders.** Each one appears in orOS under `Drive/<this computer>/<folder>`.

The app then lives in the tray, as the orOS mark in reverse colours (a gold tile, so it is not mistaken for the orOS app's dark one) with a dot for the state (on GNOME the tray needs the AppIndicator extension; without it the settings page is the way in), starts at login if you tick it (Settings › "Show the icon in the tray" hides the icon; orOS Drive keeps syncing, and starting it again from the Start menu or the applications menu opens the settings), and syncs when a mirrored folder changes, when the Vault changes (checked every 30 seconds) and every 10 minutes.

**With installed orOS** (its setup installs orOS Drive too, ticked by default; on Linux the orOS .deb and AppImage carry it): orOS starts orOS Drive with the computer and shows it in the one orOS icon in the tray (an "orOS Drive" menu with the state, Sync now, Pause and Settings), so orOS Drive shows no icon and has no login start of its own. It stays its own program: its folder, settings, sign-in, Explorer folder and uninstaller are the same as above, and the Dropbox sign-in works while orOS holds the sign-in port (orOS passes the answer on). Uninstalling orOS can keep orOS Drive; it then shows its own icon and starts at login again. `orosdrive manage --by <orOS program>` / `orosdrive manage off` is how orOS's setup hands it over and takes it back; only one orOS Drive app runs per user either way.

**Your usual folders in one click.** Once signed in and unlocked, the Folders card offers this computer's Documents, Pictures, Music, Videos, Downloads and Desktop (on Windows wherever they really are, also inside OneDrive). One button adds the ones that exist and are not mirrored yet, after weighing them together against the cloud's free space ("Add anyway" when they don't fit), and on Linux also shows the whole orOS disk at `~/orOS`.

**Set up from orOS, without signing in again.** orOS on the same computer (installed, Portable or orOS USB) can hand this app the sign-in and passphrase it already has (Settings or Files in orOS, through its launcher; `orosdrive pair` on standard input). This is the same bundle orOS's "Add a browser" gives a new browser. The sign-in is checked with the cloud before anything is saved. The passphrase only unlocks the vault key and is never stored. With the usual folders asked for, they follow in the same step. Because orOS uses the same sign-in, signing out here only forgets it and never revokes it, so orOS stays signed in. A sign-in of the app's own clears that mark. A Drive already signed in to another account refuses.

### What happens to your files

- Changes go both ways: new files, edits, renames (as delete + add) and deletions.
- **The same file changed on both sides:** the computer's version keeps the name, orOS's version is kept beside it as `name (conflict YYYYMMDD-HHMMSS).ext`, on both sides. Deleted on one side but edited on the other: the edit wins.
- **The first sync of a folder only adds.** Nothing is deleted on either side until both sides have seen a file.
- **Many deletions at once** (more than 50, adjustable) wait for your yes in the settings page. In the Explorer folder, shortcuts without content to this computer's own mirrored files (Drive/<device>) are not asked about twice: the mirrored folder already asked.
- **A missing folder** (an unplugged disk) pauses that folder; it is never read as "everything was deleted". An empty Vault after a reset stops the mirror instead of rebuilding it.
- **Files deleted here because they were deleted in orOS** go to the orOS Drive trash (Settings › Open the trash) for 30 days.
- Files bigger than 4 GB (500 MB on Android; adjustable) stay on this computer and are listed. Lock and temp files (`~$*.docx`, `*.part`, `*.tmp`, `Thumbs.db`, `.DS_Store`) are never mirrored. Names Windows cannot hold (`a:b.txt`) stay in orOS and are listed.
- A file that changed in the last 3 seconds waits for the next pass, and a local change made while syncing always wins.

### The orOS disk as a folder (Linux)

Settings › "The orOS disk as a folder" (or `orosdrive mount`) shows the whole orOS disk at `~/orOS` while the app runs. Files download when a program opens them and upload when it saves them; what you opened stays in a cache (2 GB, the oldest copies go first). Saving works like anywhere else: programs that write a temp file and rename it over the original (office suites, editors) are fine, and their lock and temp files stay on this computer. A file changed in orOS while you had it open is kept beside yours as a conflict copy; a folder you delete keeps any file someone else changed meanwhile. On Linux the folder keeps working without the network: it shows the last list it read, and a file saved while orOS can't be reached is kept in the outbox (`cache/outbox`, never cleared with the cache), shown as saved, and sent when the network is back, with the usual conflict copy if the file changed in orOS meanwhile; the settings page says how many wait. Deleting or renaming a file in orOS still needs the network. On Linux the folder also leaves out this computer's own `Drive/<device>` folder and every mirrored folder's orOS folder (their files are on the computer already), and the settings page has "Available without internet": tick a folder and its files download in the background (checked every 10 minutes) and open without the network; at least 5 GB of the disk always stay free, so a file that would not fit waits. On Linux it needs FUSE (`fuse3`, present on most desktops). On Windows (10 1709 or later) it uses Cloud Files, the system OneDrive uses: every file is listed with its size and date and downloads when a program opens it; deleting or renaming in Explorer reaches orOS first (and fails if orOS can't be reached, so nothing comes back on its own). While the vault is locked the folder stays, but files never opened can't be opened. Turning the setting off (also while the vault is locked or the app is not running, and when uninstalling) keeps the files you opened as normal files and removes the rest (they are in orOS). Empty folders you make here show on this computer until a file goes in them (the vault keeps files only).

### Back up to a disk

Settings › "Back up to a disk" keeps dated copies of folders of this computer (the mirrored ones are offered, any other can be added) on a disk you plug in: once a day while the disk is plugged in, or each time it is plugged in, or with "Back up now". The copies go to `<chosen folder>/orOS backup/<computer name>/<date_time>/` as plain folders, readable on any computer without orOS Drive. A file that did not change since the last copy is a hard link to it where the disk allows (NTFS, ext4, APFS; not FAT or exFAT), so it takes its space once. The newest copies stay (7 unless you choose another number); your folders are never changed. Each copy's list (`backup.json`) is written last, after the files reached the disk: a copy without it (stopped, disk pulled, disk full) is never offered and is removed at the next run, and older copies are kept. The disk is marked when you set it up (`orOS backup/disk.json`), so nothing is ever written to another disk or to an empty mount point. "Copies" lists the complete copies: open one, restore a whole folder next to the original ("Docs (backup 2026-12-19 1530)") or find one file and restore it beside the original ("a (backup 2026-12-19 1530).txt"); nothing is ever overwritten. At least 512 MB of the disk always stay free. Before a copy counts, every file is read back from the disk and compared with what was written; the page says "Checked ✓", or lists the files that did not match, which the next run copies again. "Skip cache folders" (off by default) leaves out folders named cache, .cache, node_modules, __pycache__ and .tmp. The backups need neither the cloud nor the vault key.

The device's folder in orOS is `Drive/<computer name>`; `OROS_DRIVE_DEVICE` names it instead where every computer has the same name (orOS USB sets it per stick). A name saved in the settings wins.

## Command line

```
orosdrive [run] [--no-tray] [--background]   the app (no tray: servers)
orosdrive manage --by <orOS program> | off   orOS shows this app in its tray icon, or stops
orosdrive open                    open the settings page of the running app
orosdrive login [--paste]         sign in to the Dropbox orOS syncs with
orosdrive login --nextcloud <server> [--dir /orOS]
orosdrive login --webdav <url> --user <name> [--dir /orOS]
                                  your own server (app password asked, or OROS_DAV_PASSWORD)
orosdrive unlock                  unlock with the orOS sync passphrase
orosdrive add [--name N] [--anyway] <folder>  mirror a folder (--anyway: even when it is bigger than the free space in the cloud)
orosdrive folders | remove <name> | sync
orosdrive status                  account and vault summary
orosdrive ls [-l] [path]          list the orOS disk, e.g. `orosdrive ls -l Docs`
orosdrive pull <path> <dir>       copy a file or folder out of the Vault
orosdrive mount [<folder> | off]  show the whole orOS disk as a folder (Linux, Windows)
orosdrive usage [--clean]         space in the cloud; --clean removes content unused for 30 days
orosdrive logout
```

When the app is running, `add`, `remove`, `unlock` and `sync` go through it. `--paste` signs in on machines without a browser.

## Downloads

Releases (tag `v*`, or Actions › Release › "Run workflow" with a version) carry the Windows setup (one for x64 and ARM64; uninstalling turns a folder showing the orOS disk back into a normal folder and offers to delete the settings and sign-in, never your folders), Windows zips (`orOS Drive.exe` without a console window + `orosdrive.exe` for the terminal), Linux tarballs and `.deb` packages for amd64 and arm64. Every CI run attaches the same files as the `orosdrive` artifact. The Windows exe is not signed yet, so SmartScreen may warn the first time ("More info › Run anyway").

**Check a download.** Every release file is in `SHA256SUMS.txt` and carries a build provenance attestation: `gh attestation verify <file> --repo koulaxizis/oros-drive` proves it was built by the Release workflow from this repository's code (releases after 0.3.2). The build is also reproducible: `go version -m "orOS Drive.exe"` names the commit and Go version, and building that commit with the flags in `packaging/package.sh` gives the same bytes. The exe carries version details and an application manifest (`packaging/winres`), but it is unsigned, so an antivirus may still flag it with a heuristic (a name ending in `!ml`). Check the file as above and report the false positive to the vendor (Microsoft: https://www.microsoft.com/wdsi/filesubmission).

Also on Windows: `scoop bucket add oros-drive https://github.com/koulaxizis/oros-drive` then `scoop install oros-drive` (the portable zip; the bucket in `bucket/` is updated by every release), and `winget install koulaxizis.orOSDrive` once winget-pkgs has accepted it (the Release workflow opens that pull request when the `WINGET_TOKEN` secret is set).

The app asks GitHub once a day whether a newer release exists and, if so, shows its download page in the settings and the tray menu. It never downloads or installs anything by itself; Settings › "Tell me about new versions" turns the check off.

## How it works

orOS keeps your disk in `/vault` of its Dropbox app folder, or in `<folder>/vault` on a WebDAV server (the format is described in `OROS_BIBLE.md` of [koulaxizis/oros](https://github.com/koulaxizis/oros), section "vault.js"):

- `key.json`: one random 32-byte vault key, wrapped with your sync passphrase (PBKDF2-SHA-256, 600,000 rounds, AES-GCM). A passphrase change re-wraps it; the key itself stays.
- `manifest.json`: AES-GCM sealed list of every file (path, SHA-256, size, date).
- `objects/<HMAC>`: each file's content, sealed with the vault key, named by an HMAC of its hash so nobody can test whether a known file is stored.

Deleted and replaced files leave their objects behind (orOS itself never removes them). The clean-up removes only objects under `objects/` that no manifest entry names (by either name an entry can have) and that Dropbox stored more than 30 days ago. It removes nothing without a manifest, nothing when fewer than nine in ten of the named objects are listed (a partial listing or a wrong key), and stops as soon as the manifest changes. It never runs on its own.

On WebDAV the ETag is the revision: the manifest is written with `If-Match` (or `If-None-Match: *` for the first one), exactly like orOS. Before anything is saved, orOS Drive checks the server the way orOS does: it must answer WebDAV, let it write, refuse a stale `If-Match` and a second create, and give a new strong ETag for every write. A server that fails (for example one whose ETags change only once a second) is refused with one sentence saying why, because two devices could otherwise overwrite each other. Big content goes up in pieces on Nextcloud. Signing in to a different cloud makes the next pass a first sync for every folder, so nothing is deleted because the new cloud lacks it.

orOS Drive implements the same format and the same rules (conditional writes on the manifest revision, a downloaded file must match its hash, an absent manifest deletes nothing), in Go:

| Package | |
|---|---|
| `vault/` | crypto, key file, manifest, download/upload, `DirStore` (a vault in a folder) |
| `dropbox/` | Dropbox API v2: PKCE sign-in, refresh, conditional uploads, upload sessions, retries |
| `webdav/` | WebDAV and Nextcloud: the server check, ETag conditional writes, chunked uploads, Login Flow v2; `webdav/davtest` is a fake server for tests |
| `mirror/` | the two-way mirror: scan, three-way merge per file, conflict copies, trash, safety limits |
| `vdisk/` | the whole disk as a file system: on-demand downloads, cache, conflict-safe writes; `vdisk/fusefs` mounts it on Linux, `vdisk/cloudfiles` shows it in Windows Explorer |
| `mobile/` | the API the orOS Android app binds with gomobile (phone folders, the Files-app provider) |
| `app/` | the desktop app: background loop, folder watcher, settings page (`app/web`), tray, autostart |
| `internal/secret/` | keychain storage for the cloud sign-in (Dropbox token or WebDAV app password) and the vault key |
| `internal/config/` | settings (`app.json`) and per-folder state |
| `cmd/orosdrive/` | the program: the app and the command line |
| `packaging/` | release files (`package.sh`), the Windows version details, manifest and icon inside the exe (`winres`, standard library only), the Windows setup (`windows/oros-drive.iss`, tested by `windows/test-setup.ps1`) and the smoke test CI runs on Windows and Linux |
| `interop/` | runs the real `sync.js` + `vault.js` in Node to hand vaults back and forth |

## Tests

```
go test ./...                               # unit tests, golden vaults written by vault.js
OROS_SRC=../oros go test ./interop/         # against the live orOS code (needs Node), on Dropbox and WebDAV
OROS_DAV_TEST_URL=https://… OROS_DAV_TEST_USER=… OROS_DAV_TEST_PASS=… go test -run RealServer ./webdav/
                                            # the server check and every store promise on a real server
```

CI runs both on every push, the interop job with `sync.js` and `vault.js` from orOS `main`, so a format change in orOS that this code does not follow turns CI red.

## Plan

1. Core + compatibility proof (done)
2. orOS: Drive folders load on demand in the browser, so phones don't fill up (done)
3. Desktop mirror for Windows and Linux (done)
4. Android mirror inside the orOS Android app (done)
5. Virtual drive on Linux (FUSE) and Android (Files app)
6. Virtual drive on Windows (Explorer, Cloud Files API) (this)
7. Clean-up of unused objects, very large files

## Licence

MIT, see [LICENSE](LICENSE).

orOS Drive is built with [Go](https://go.dev/) and these Go modules: [fyne.io/systray](https://github.com/fyne-io/systray) (Apache-2.0), [fsnotify](https://github.com/fsnotify/fsnotify) (BSD-3-Clause), [go-fuse](https://github.com/hanwen/go-fuse) (BSD-3-Clause), [go-keyring](https://github.com/zalando/go-keyring) (MIT) with [wincred](https://github.com/danieljoos/wincred) (MIT) and [godbus](https://github.com/godbus/dbus) (BSD-2-Clause), and golang.org/x/sys and x/term (BSD-3-Clause, The Go Authors; x/mobile too in the Android build). Every release file carries their full licence texts in `THIRD-PARTY-NOTICES.txt` (`packaging/notices.sh` writes it from the modules actually linked in). Thank you to all of them.

Support orOS: [useoros.online/support](https://useoros.online/support/) (merch, a one-time donation, or hiring me). orOS Drive stays free; nothing is unlocked.
