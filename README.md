# Viewer

A DOOR32 (Win32 socket) file viewer door for EleBBS, Mystic and other BBS
packages that support `DOOR32.SYS`. It displays text and ANSI files with
optional baud rate emulation and ANSI music, and browses archives with long
file names using a light bar.

Builds are available for Windows and Linux.

## Features

- **Text viewer**: full-screen scrolling, tab expansion and line wrapping;
  binary files open in a hex view.
- **ANSI viewer**: streams `.ans`, `.asc`, `.ice`, `.mus`, `.ams`, `.drk` and
  `.cia` files, or any file containing ANSI codes. Stops at the end-of-file
  marker before a SAUCE record and shows the SAUCE details on request.
- **Baud rate emulation**: from 300 to 115200 baud, set on the command line or
  changed live. A keypress interrupts slow output without breaking an ANSI
  sequence.
- **ANSI music**: recognises every common form: `ESC[M` (including `ESC[MF`
  and `ESC[MB`), BananaCom `ESC[N` and SyncTERM `ESC[|`, each ending with
  Ctrl-N (0x0E). Music can be passed through, converted to another form for
  the caller's terminal, or removed. In Windows local mode it plays through the
  PC's sound card.
- **Image viewer**: JPEG, JPEG XL, PNG, GIF, BMP, TIFF and WebP. Images are
  scaled to fit the screen and shown as Sixel graphics with an adaptive
  256-color palette when the caller's terminal supports Sixel, or as
  16-color ANSI half blocks otherwise. Sixel images are always sent at full
  speed; baud rate emulation applies only to the ANSI block display. A
  keypress interrupts a slow image cleanly. The status line shows a spinner
  while the image is decoded, then a progress bar with the amount sent and
  the time left. When the terminal reports its character cell size, Sixel
  images are sent in horizontal strips, so the picture fills in as it arrives
  even on terminals that only draw a Sixel image once it is complete.
- **Video previews**: MP4, MKV, WebM, AVI, MOV, WMV, MPEG and other formats
  ffmpeg can read play at up to 4 frames a second, drawn with Sixel or ANSI
  blocks. On terminals with SyncTERM's BBS audio support (SyncTERM, IcyTERM,
  RGTerm) the soundtrack plays along, sent 2 minutes at a time as Opus,
  Vorbis, FLAC or WAV, whichever the terminal reports it can decode. The
  picture follows the sound: the clock starts when the terminal reports the
  sound playing, and frames the connection is too slow for are skipped
  rather than falling behind. Without sound, frames keep the same real-time
  pace.
  Requires `ffmpeg.exe` beside `viewer.exe`, on the PATH, or given with `-F`.
- **Audio playback**: MP3, WAV, FLAC, OGG/Opus, M4A, AAC and other formats
  ffmpeg can decode. On SyncTERM, IcyTERM and RGTerm the sound is sent the
  same way as a video soundtrack (2 minutes at a time as Opus, Vorbis, FLAC
  or WAV). In Windows local mode it plays through the PC's sound card. Album
  art is shown when the file has it. Audio-only MP4/WebM files take this path
  too. Requires `ffmpeg.exe` as for video, and a terminal with BBS audio
  (or Windows local mode).
- **PDF viewer**: pages are rasterized at a readable resolution (about 150 DPI),
  fitted to the terminal width, and scrolled vertically — not shrunk to fit
  the whole sheet on one screen. Left/Right change pages; Up/Down and
  PgUp/PgDn scroll. Full-page rendering uses `pdftoppm`, `mutool`,
  Ghostscript (`gswin32c`) or ImageMagick, looked up beside `viewer.exe`,
  in the ffmpeg folder (`-F`), then on the PATH. Without those tools, scanned
  pages that embed a JPEG/PNG still display, and text PDFs open in the text
  viewer.
- **Archive browser**: light-bar file list with size, compression ratio, date
  and time, plus a details screen for each file (full long name, folder,
  sizes, method, CRC-32, attributes, host OS, comments). Files inside archives
  can be opened in the matching viewer, including archives inside archives.
- **Long file names**: Unicode names are converted to the BBS character set
  (CP437).
- **Robust connection handling**: telnet control bytes are filtered, the
  caller's screen size is detected automatically, hangups are detected, and
  the BBS's time limit and an idle timeout are enforced. Idle timeout
  disconnects the caller (the socket is shut down) instead of returning to
  the BBS.

### Supported archives

| Format | File list | View files inside |
|---|---|---|
| ZIP (incl. ZIP64 and BBS `.z??` names such as `.z01`) | Yes | Stored, Deflate, BZip2 |
| RAR 4 and RAR 5 | Yes | Stored entries only |
| ARJ | Yes | Stored entries only |
| LHA / LZH (header levels 0-2) | Yes | Stored entries only |
| TAR | Yes | Yes |
| `.gz`, `.tgz`, `.bz2`, `.tbz2` | Unpacked first, then viewed or listed | Yes |

7-Zip archives are not supported. Encrypted entries and files split across
volumes are listed but cannot be viewed.

## Download

Prebuilt zip archives are in the [`releases`](releases/) folder and on the
[GitHub Releases](https://github.com/martykazmaier/viewer/releases) page.
Each zip contains the binary, `README.md`, `LICENSE` and `FILE_ID.DIZ`.

| File | Platform |
|---|---|
| `viewer-win32.zip` | Windows, 32-bit (also runs on 64-bit Windows) |
| `viewer-linux-386.zip` | Linux, 32-bit x86 |
| `viewer-linux-amd64.zip` | Linux, 64-bit x86 |
| `viewer-linux-arm64.zip` | Linux, 64-bit ARM (e.g. Raspberry Pi 4/5) |

## Usage

```
viewer [options] <file>
```

| Option | Meaning |
|---|---|
| `-D<path>` | `DOOR32.SYS` file, or the folder that contains it |
| `-H<n>` | Socket handle passed by the BBS (overrides `DOOR32.SYS`) |
| `-L` | Local mode (sysop console, no socket) |
| `-B<baud>` | Baud rate emulation for file display: 300 to 115200; 0 = off (default) |
| `-T<min>` | Idle timeout in minutes (default 5, 0 = none) |
| `-S<cols>x<rows>` | Force the screen size, e.g. `-S80x25` (default: auto-detect) |
| `-M<mode>` | ANSI music handling (see below) |
| `-G<mode>` | Graphics: `auto` (default), `sixel` or `ansi` (see below) |
| `-F<path>` | `ffmpeg.exe`, or the folder containing it, for video previews (default: beside `viewer.exe`, then the PATH) |
| `-N<n>` | Node number (accepted for compatibility, ignored) |

Options use the BBS style with the value attached (`-B2400`, not `-B 2400`).
Everything that isn't an option is taken as the file name, so paths with
spaces work with or without quotes.

If neither `-D` nor `-H` gives a socket, the viewer runs in local mode.

### ANSI music modes

| Mode | Sends to the caller |
|---|---|
| `pass` (default) | Music sequences exactly as they are in the file |
| `sync` | Converted to `ESC[|` (plays in SyncTERM without extra settings) |
| `banana` | Converted to BananaCom `ESC[N` |
| `ansi` | Converted to `ESC[M` |
| `strip` | Music removed, for terminals that would print it as text |

### Graphics modes

| Mode | Behavior |
|---|---|
| `auto` (default) | Sixel if the terminal reports Sixel support, otherwise ANSI half blocks |
| `sixel` | Always Sixel, for terminals that support it but don't report it |
| `ansi` | Always ANSI half blocks |

In `auto` mode the viewer asks the terminal once per session, the first time
an image is opened. It sends the standard Device Attributes query and SyncTERM's
own (CTerm) query, and accepts Sixel if either reply lists feature 4. It also
asks for the pixel size of the screen and character cells so images fill the
screen; if the terminal doesn't answer, it assumes 8x16-pixel cells. In
Windows local mode the replies can't be read, so use `-Gsixel` with a Sixel
terminal such as Windows Terminal.

## BBS setup

Set the viewer up as a DOOR32 (socket) door and pass either the drop file or
the socket handle:

```
viewer-win32.exe -D<node drop-file folder> -B2400 -T15 "C:\files\art\Some Long Name.ans"
viewer-win32.exe -H<socket handle> "C:\files\uploads\Some Archive.zip"
```

The macros that insert the node folder or socket handle differ between EleBBS
and Mystic; check your BBS's door command reference.

The viewer reads these `DOOR32.SYS` lines: line 1 (connection type: 0 =
local, 2 = telnet; serial connections are not supported), line 2 (socket
handle) and line 9 (minutes left).

### Launching from another door

The viewer can be started from another door, such as a file listing door.

- **Windows:** the launching door should start the viewer with handle
  inheritance (`CreateProcess` with `bInheritHandles = TRUE`). If it doesn't,
  the viewer copies the socket from its parent process (or a `cmd.exe`
  wrapper, or the BBS) automatically.
- **Linux:** the launching door must leave the socket descriptor open when it
  starts the viewer.
- Don't capture the viewer's standard output: everything is sent to the
  caller over the socket, so captured output is always empty.
- Don't read from the socket while the viewer runs, or the caller's keypresses
  won't reach it. Wait for the viewer to exit, then redraw your screen (the
  viewer clears it on exit).
- Pass the full long file name, quoted.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Caller exited normally, or the BBS time limit ran out |
| 1 | Viewer could not start; the reason is in `viewer.log` next to the program |
| 2 | Caller hung up, or idle timeout disconnected them |

## Keys

**Archive list:** Up/Down, PgUp/PgDn, Home/End to move the light bar; Enter
to view the file (folders and files that can't be viewed open the details
screen instead); `D` or Right for details; `C` for the archive comment; `Q`,
Esc or Left to exit.

**Details screen:** Up/Down (or `P`/`N`) for the previous or next file;
PgUp/PgDn to move a page of files; Home/End; Enter to view; `Q`, Esc or
Backspace to return to the list.

PgUp, PgDn, Home and End are recognized in the codes sent by SyncTERM and
other ANSI-BBS terminals (`ESC[V`, `ESC[U`, `ESC[H`, `ESC[K`) as well as the
VT/xterm forms (`ESC[5~`, `ESC[6~`, `ESC[1~`, `ESC[4~`, `ESC[H`, `ESC[F`).

**Text and hex viewer:** Up/Down, PgUp/PgDn (also Space, `+` and `-`),
Home/End to scroll; `B` to change the baud rate; `Q` or Esc to close.

**Image viewer:** `M` to switch between Sixel and ANSI blocks; `B` to change
the baud rate (ANSI blocks only); `R` to redraw; `I` for image and terminal information; Enter,
Space, `Q` or Esc to close.

**Audio:** `P` or Space to pause and resume; Left/Right to jump back or ahead
(a sixteenth of the file, at least 10 seconds); Home to go back to the start;
`M` to switch artwork between Sixel and ANSI; `R` to redraw; `I` for details;
Enter, `Q` or Esc to close. Playback pauses at the end; `P` starts again
from the beginning.

**PDF:** Up/Down to scroll a line, PgUp/PgDn (also Space, `+` and `-`) to
scroll a screen (previous/next page at the ends); Left/Right to change page;
Home/End for the top or bottom of the page (first/last page if already there);
`M` to switch between Sixel and ANSI blocks; `B` to change the baud rate
(ANSI blocks only); `R` to redraw; `I` for PDF details; Enter, `Q` or Esc
to close. Text-only PDFs use the text viewer keys.

**Video:** `P` or Space to pause and resume; Left/Right to jump back or ahead
(a sixteenth of the video, at least 10 seconds), also while paused; Home to
go back to the start; `A` to turn the sound off or on; `M` to switch between
Sixel and ANSI blocks; `R` to redraw; `I` for video and sound details (pauses
playback); Enter, `Q` or Esc to close. Playback pauses at the end; `P` then
starts again from the beginning.

**After an ANSI file:** Enter, Space, `Q` or Esc to close; `R` to replay;
`B` to change the baud rate; `M` to change the music mode (when the file has
music); `I` for SAUCE information (when present).

## Platform notes

- **Windows:** local mode uses the console with CP437 output and plays ANSI
  music through the sound card.
- **Linux:** the BBS passes the socket as a file descriptor (`DOOR32.SYS` or
  `-H`). Local mode uses stdin/stdout in raw mode, which also works as a
  stdio door. There is no local sound, so ANSI music is always sent on to the
  terminal.

## Building

Requires Go 1.26 or later. On Windows, run:

```
build.cmd
```

This writes all four binaries to `releases/`. To build one target by hand:

```
set CGO_ENABLED=0
set GOOS=linux
set GOARCH=arm64
go build -trimpath -ldflags "-s -w" -o releases\viewer-linux-arm64 .
```

`go test .` runs the archive, ANSI music and image tests. On Windows with
7-Zip installed, the test archives are also checked against 7-Zip. The JPEG XL
samples in `testdata/` come from
[jxl-go](https://github.com/kpfaulkner/jxl-go) (MIT license), which is also
the JPEG XL decoder used by the viewer. A copy of jxl-go is kept in
`third_party/jxl-go` with two fixes so it compiles for 32-bit targets.

## Source layout

| File | Purpose |
|---|---|
| `main.go` | Command line, `DOOR32.SYS`, startup |
| `session.go` | Connection I/O, key decoding, baud pacing, screen helpers |
| `sys_windows.go`, `sys_linux.go` | Platform sockets, console and sound |
| `view.go` | Picks the right viewer for a file |
| `textview.go` | Text and hex viewer |
| `ansiview.go` | ANSI viewer and SAUCE |
| `music.go` | ANSI music detection, conversion and playback |
| `imageview.go` | Image decoding, Sixel encoder and ANSI block renderer |
| `videoview.go` | Video playback via ffmpeg, synced to SyncTERM APC audio |
| `audioview.go` | Audio playback via ffmpeg and SyncTERM APC (or the Windows sound card) |
| `pdfview.go` | PDF pages via pdftoppm/mutool/Ghostscript, embedded images or text |
| `arcview.go` | Archive light bar and details screen |
| `archive.go`, `arc_zip.go`, `arc_rar.go`, `arc_dos.go` | Archive readers |
| `cp437.go`, `textutil.go` | Character set and text helpers |

## License

Copyright (C) 2026 Martin Kazmaier.

This software may be distributed under the terms of the
[Q Public License version 1.0](LICENSE).
