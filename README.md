# FolderRecall

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Windows](https://github.com/end2endzone/FolderRecall/actions/workflows/build_windows.yml/badge.svg)](https://github.com/end2endzone/FolderRecall/actions/workflows/build_windows.yml)
[![Github Releases](https://img.shields.io/github/release/end2endzone/FolderRecall.svg)](https://github.com/end2endzone/FolderRecall/releases)
[![Downloads (all time)](https://img.shields.io/github/downloads/end2endzone/FolderRecall/total?logo=github)](https://github.com/end2endzone/FolderRecall/releases/latest)
[![Downloads (latest)](https://img.shields.io/github/downloads/end2endzone/FolderRecall/latest/total?logo=github)](https://github.com/end2endzone/FolderRecall/releases/latest)

Periodically snapshot your Windows File Explorer windows to a database so you can reopen them after a crash or reboot.



## Status

Build:

| Service/Platform    | Build                                                                                                                                                                                   | Tests                                                                                                                                                                                                                                                  |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Windows Server 2019 | [![Build on Windows](https://github.com/end2endzone/FolderRecall/actions/workflows/build_windows.yml/badge.svg)](https://github.com/end2endzone/FolderRecall/actions/workflows/build_windows.yml) | [![Tests on Windows](https://img.shields.io/endpoint?url=https://gist.githubusercontent.com/end2endzone/58cf6c72c08e706335337d5ef9ca48e8/raw/FolderRecall.main.Windows.json)](https://github.com/end2endzone/FolderRecall/actions/workflows/build_windows.yml) |



## Overview

Windows does not always reopen your File Explorer windows after a crash, a forced update or a reboot. If you work with many folders open at once, getting them all back by hand takes time.

FolderRecall is a console/terminal application that runs in the background and records which folders are open in File Explorer at a regular interval. Each record, called a *snapshot*, is saved to a local SQLite database. When you need your folders back, run `fldrecall --recall` (or use the provided shortcut), pick a snapshot, and FolderRecall reopens its folders allowing you to resume your work.



### Features

- **Monitoring:** takes a snapshot of all open File Explorer folders at a set interval (30 seconds by default).
- **Recall:** lists recent snapshots (one per day for the last 5 days, one per hour for the last 24 hours, and the 10 most recent) and reopens the folders of the one you choose.
- **Cleanup:** deletes snapshots older than a given age to keep the database small.
- **Export:** writes all snapshots to a JSON file. Useful for creating a human readable backup.
- **Install / Uninstall:** creates or removes Start Menu shortcuts for common commands. Optionally also install monitoring shortcuts when auto-starts is enabled.
- **Self-contained:** a single executable with no external dependencies and no external library (dll files).
- **Easy user interface** provides a Text User Interface for  advanced commands or for picking values when there are multiple choices.
- **Multi-architecture:** supports Windows AMD64 and ARM64 CPU architectures.



## Requirements

- Windows 10 or later.



## Installation



### With the MSI installer

Download the [latest release](https://github.com/end2endzone/FolderRecall/releases/latest) installer `fldrecall-windows-<arch>.msi` that matches your architecture and run it. No administrator rights are needed: the installer is per-user.

The msi installer installs the main binary file `fldrecall.exe` to `%LOCALAPPDATA%\Programs\FolderRecall`.

During installation, it automatically runs `fldrecall --install --autostart` to create the [shortcuts listed below](#shortcuts), including the Startup shortcut that starts monitoring at each sign-in (see the Windows Defender warning in [Start FolderRecall in monitoring mode with Windows](#start-folderrecall-in-monitoring-mode-with-windows)).

To uninstall, remove *FolderRecall* from *Settings > Apps > Installed apps*. The msi uninstaller automatically runs `fldrecall --uninstall` to delete all the shortcuts, then deletes the executable. Your database (`%USERPROFILE%\fldrecall.db` by default) is kept.



### Download pre-build binary

1. Download the [latest release](https://github.com/end2endzone/FolderRecall/releases/latest) executable `fldrecall-windows-<arch>.exe` that matches your architecture or a previous version from the [Releases](https://github.com/end2endzone/FolderRecall/releases) page.
2. Copy the executable to a permanent location, for example `%LOCALAPPDATA%\Programs\FolderRecall`.
3. For conveniance, rename the executable from `fldrecall-windows-<arch>.exe` to `fldrecall.exe` to keep your previous shortcuts, scripts and command line working.
4. Run the following to install:

   ```text
   fldrecall --install
   ```

`--install` creates the following shortcuts, all pointing to the executable's current location:



### Build from sources

See [build it from source](#building-from-source).



### Shortcuts

When installed, the application creates the following list of shortcuts:

| Shortcut | Location | Runs |
| --- | --- | --- |
| `FolderRecall - Monitor.lnk` | Start Menu | `fldrecall --monitor --interval 300` |
| `FolderRecall - Recall.lnk` | Start Menu | `fldrecall --recall --tui` |
| `FolderRecall - Cleanup.lnk` | Start Menu | `fldrecall --cleanup --age 1w` |
| `FolderRecall - Uninstall.lnk` | Start Menu | `fldrecall --uninstall` |
| `FolderRecall - Open Startup Folder.lnk` | Start Menu | Opens the Startup folder (`shell:startup`) |

To remove the shortcuts, run `fldrecall --uninstall`.

> [!NOTE]  
> Note that this step is done automatically when uninstalling from the msi.



### Start FolderRecall in monitoring mode with Windows

Monitoring does not start with Windows by default. To start it automatically at each sign-in, register the use one of the following:

- **Manually:** 
  1. Press `Win+R` and open `shell:programs`.
  2. Copy the shortcut `FolderRecall - Monitor.lnk`
  3. Press `Win+R`, open `shell:startup` and paste it there.

- **Automatically:**  
  Run `fldrecall --install --autostart`. The `--autostart` option creates a shortcut called `FolderRecall.lnk` in the Startup folder (`shell:startup`) which starts FolderRecall in monitoring mode at each sign-in.

  > [!WARNING]  
  > Windows Defender may quarantine the FolderRecall executable and its shortcuts when using `--autostart`. This sometime happends because the application registers itself to start with Windows. If this happens, see *Protection history* in Windows Security to restore it.

  `fldrecall --uninstall` only removes the Startup shortcut created by `--autostart`. If you copied the shortcut manually, delete it yourself from `shell:startup`.



## Command line interface

```text
fldrecall <command> [options]
```

Run exactly one command per call. If you give no command or more than one, `fldrecall` prints an error and the usage text.



### Commands

| Command | Description |
| --- | --- |
| `--monitor` | Take a snapshot of all open File Explorer folders every `--interval` seconds and save it to the database. Runs until you press `Ctrl+C`. |
| `--recall` | List candidate snapshots, ask which one to restore, ask for confirmation, then reopen its folders. Text user interface available. |
| `--print` | Print the folders currently open in File Explorer. Does not use the database. |
| `--cleanup` | Delete snapshots older than `--age`. Asks for confirmation first. |
| `--export <path>` | Export all snapshots from the database to the JSON file `<path>`. |
| `--install` | Create the application shortcuts in the Start Menu (see [Installation](#installation)). Add `--autostart` to also install shortcut that start monitoring when you sign-in. |
| `--uninstall` | Delete the shortcuts created by `--install`, including the ones create by `--autostart`. |
| `--version` | Print the product version. With `--verbose`, also print the build metadata. |
| `--help`, `-h` | Print the usage text. |



### Options

| Option | Default | Description |
| --- | --- | --- |
| `--dbpath <path>` | `%USERPROFILE%\fldrecall.db` | Path to the SQLite database file. The file and its tables are created if they do not exist. |
| `--interval <seconds>` | `30` | Time between two snapshots when using `--monitor`. |
| `--age <duration>` | `1w` | Maximum age of snapshots to keep when using `--cleanup`. |
| `--autostart` | false | Used with `--install`. Also create a shortcut in the Startup folder (see [Start monitoring with Windows](#start-monitoring-with-windows)). |
| `--no-header` | | Do not print the product name and version before running the command. |
| `--tui` | false | Enable TUI mode. Use a text user interface for commands that support it such as `--recall`. |
| `--verbose` | | Print more details, such as the number of snapshots deleted or exported. |

Flags can be written with one or two dashes (`-monitor` or `--monitor`). Values can be given as `--age 3d` or `--age=3d`.



### Duration strings

`--age` takes a positive whole number followed by a unit:

| Unit | Meaning | Example |
| --- | --- | --- |
| `s` | seconds | `90s` |
| `m` | minutes | `30m` |
| `h` | hours | `8h` |
| `d` | days | `3d` |
| `w` | weeks | `1w` |
| `M` or `mo` | months | `6mo` |
| `y` | years | `1y` |



### Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success. |
| `1` | The command failed. |
| `2` | Unexpected error or panic error. |
| `3` | Invalid command. No command specified, or more than one command specified. |
| `4` | File not found. |
| `5` | Invalid arguments. |
| `6` | Database open failed. |
| `7` | Database existing tables check failed. |
| `8` | Database tables creation failed. |



### Examples

Print the folders open right now:

```text
fldrecall --print
```

Take a snapshot every minute, using a custom database:

```text
fldrecall --monitor --interval 300 --dbpath D:\Backup\fldrecall.db
```

Choose a snapshot and reopen its folders:

```text
fldrecall --recall
```

Delete snapshots older than 3 days and show how many were removed:

```text
fldrecall --cleanup --age 3d --verbose
```

Export all snapshots to JSON:

```text
fldrecall --export %USERPROFILE%\fldrecall.json
```

Print the version and build metadata:

```text
fldrecall --version --verbose
```


## Building from source

### Prerequisites

- [Go](https://go.dev/dl/) (minimum version listed in [go.mod](go.mod))
- [goversioninfo](https://github.com/josephspurrier/goversioninfo), which embeds the icon and version information in the executable:

  ```text
  go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest
  ```

- [gotestsum](https://github.com/gotestyourself/gotestsum), to run the tests:

  ```text
  go install gotest.tools/gotestsum@latest
  ```

- [WiX Toolset v5 CLI](https://github.com/wixtoolset/wix/releases/tag/v5.0.2), to build the MSI installer (optional). Install `wix-cli-x64.msi`.



### Build

```text
ci\windows\build.bat
```

The script runs `go generate ./...` (which creates `versioninfo.json` from [versioninfo-template.json](versioninfo-template.json) and the [VERSION](VERSION) file), then builds `bin\fldrecall.exe`. Set the `GOARCH` environment variable to `amd64` or `arm64` to cross-compile.

To build the MSI installer after the executable:

```text
ci\windows\build-msi.bat
```

The script packages `bin\fldrecall.exe` into `bin\fldrecall.msi` from [installer/windows/FolderRecall.wxs](installer/windows/FolderRecall.wxs), using the same `GOARCH` value as the build.



### Test

```text
ci\windows\test.bat
```



### Clean

```text
ci\windows\clean.bat
```


## License

This project is licensed under the MIT License. See [LICENSE](LICENSE).
