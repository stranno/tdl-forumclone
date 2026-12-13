# tdl-forumclone v0.3.5 (experimental)

**English** | [Español](README.es.md)

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)

**Independent extension for [TDL (iyear/tdl)](https://github.com/iyear/tdl)** · [TDL documentation](https://docs.iyear.me/tdl/) · [Extension guide](https://docs.iyear.me/tdl/guide/extensions/)

A native [TDL](https://github.com/iyear/tdl) extension for recreating the topics of a Telegram forum supergroup in another group and forwarding their media using the existing TDL session and MTProto. It can also create individual topics, upload local files directly to channels and groups (with or without topics), and automatically create topics from local folders. It can also migrate ordinary channels, non-forum supergroups, or individual forum topics into new or existing topics, including within the same forum, without downloading their files. Forwarding can be chronological or naturally sorted by filename.

No Telethon, bot, or additional Telegram login is required. Remote cloning does not download media to your computer. Written in Go, using `tdl/extension` v0.20.4 and `gotd/td` v0.140.0.

**Status:** Experimental. The maintainer reports successful practical use through v0.3.5. v0.3.5 synchronizes topic names and emoji, uses 4000/2000 MiB split limits, and replaces directory locks with OS-managed file locks. Local logic tests passed on Linux; the Windows x64 local test suite cross-compiled but was not run on Windows. The original development environment did not independently verify the full build or all live Telegram operations. Building requires Go 1.25.8 or later and access to dependencies.

## Features

- Clone forum topics, including empty topics, and forward their media without downloading it locally.
- Preserve topic names, icon colors, and custom emoji when creating topics; synchronize existing topic names and emoji on subsequent clone runs.
- Forward messages with or without the original forward attribution.
- Preserve captions and albums; forward in chronological order or natural filename order.
- Resume remote cloning and copy newly added messages using persistent state.
- Create individual topics or reuse existing topics by exact title.
- Upload local files and folders directly to channels, basic groups and supergroups, or create topics automatically from subfolders.
- Configure upload threads, concurrency, captions, notifications, and video/document classification, optionally using FFprobe.
- Automatically split oversized local files into binary parts of 4000 MiB (default) or 2000 MiB (`--split-size 2`), streamed directly without temporary files.
- Forward ordinary channels or individual forum topics into newly created or existing topics, with extension, filename glob and size filters, ordered inventory and incremental checkpoints.
- Preview operations without making changes; `--apply` is required to write to Telegram.

## Installation from GitHub Releases (Windows x64)

Once a compatible public release has been published, install it with TDL's native extension manager (replace `OWNER` with the GitHub repository owner):

```powershell
tdl extension install OWNER/tdl-forumclone
tdl forumclone --help
```

For subsequent updates to an extension installed from GitHub:

```powershell
tdl extension upgrade forumclone
```

Alternatively, download `tdl-forumclone-windows-amd64.exe` from this repository's Releases page, rename it to `tdl-forumclone.exe`, and run `tdl extension install --force .\tdl-forumclone.exe`. Installing from a release does not require Go. A private GitHub repository requires a suitable `GITHUB_TOKEN` as described in the [TDL extension guide](https://docs.iyear.me/tdl/guide/extensions/). If a compatible release is not available, build from source as described below.

## Build and installation (Windows 10/11 x64)

Install [Go 1.25.8 or later](https://go.dev/dl/) and TDL with an authenticated session. Open PowerShell in the repository directory:

```powershell
powershell -ExecutionPolicy Bypass -File .\build-windows.ps1
tdl extension install --force .\tdl-forumclone.exe
tdl extension list
tdl forumclone --help
```

Alternatively, build manually:

```powershell
go mod tidy
go test ./...
go build -trimpath -o tdl-forumclone.exe .
```

The included GitHub Actions workflow builds a Windows x64 executable and publishes it as a workflow artifact.

## Usage: forum cloning

You need two existing supergroups with Topics enabled, both accessible from the same Telegram account. You must have the necessary permissions to create topics and send messages in the destination group. Use numeric chat IDs from `tdl chat ls`; IDs with the `-100` prefix are also accepted. All IDs below are examples.

```powershell
# Preview topics without writing to Telegram.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only
# Preview topics and media counts (scans message history).
tdl forumclone --from 1234567890 --to 9876543210
# Create topics only, including empty topics.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only --apply
# Create remaining topics and forward photos/documents (including video and audio).
tdl forumclone --from 1234567890 --to 9876543210 --apply
# Repeat the previous command to copy only new messages.
```

To use a different TDL namespace, run `tdl -n my_session forumclone ...` (global options must precede the extension command). Do not run two processes against the same destination simultaneously.

### Cloning options

| Option | Description |
|---|---|
| `--apply` | Authorize changes. Without it, no topics are created or edited and no messages are sent. |
| `--topics-only` | Create missing topics and synchronize existing topic names and emoji without scanning history or forwarding messages. |
| `--no-sync-names` | Leave existing destination topic names unchanged. New topics still copy source names. |
| `--no-sync-icons` | Leave existing destination topic icons unchanged. New topics still copy source icons. |
| `--all` | Include regular text messages and other media. Service messages are excluded. |
| `--keep-author` | Preserve forward attribution when Telegram allows it. By default, requests `DropAuthor`. |
| `--delay 2s` | Minimum delay between writes. Default: 1 second. The TDL SDK provides flood-wait/retry middleware. |
| `--batch 50` | Maximum number of ordinary messages per request (1–100); albums are sent together. |
| `--state path.json` | Custom state file path. Use the same path between runs. |
| `--retry-pending` | With `--apply`, retry a pending batch using the same random IDs, only after inspecting the destination. |
| `--accept-pending` | With `--apply`, mark a pending batch as sent after manually verifying all its messages. |

**Choose `--all` and `--keep-author` on your first run with `--apply`, even if you start with `--topics-only`.** These options are part of the stored state to prevent accidental omissions when resuming. For example:

```powershell
tdl forumclone --from 1234567890 --to 9876543210 --all --keep-author --apply
```

### Incremental topic metadata synchronization (v0.3.5)

Full forum cloning compares titles and custom emoji IDs in already mapped topics on every run, even if there are no new messages. It edits only fields that differ, using the existing destination topic ID. A title and emoji change can be applied in a single request. Resetting the emoji restores the fallback icon. The source wins over manual destination edits unless disabled explicitly. Existing JSON state files remain compatible; no messages are forwarded again because of a metadata edit.

```powershell
# Preview names, icons and missing topics, without scanning history.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only
# Create missing topics and synchronize names/icons without forwarding messages.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only --apply
# Normal incremental cloning, including metadata synchronization.
tdl forumclone --from 1234567890 --to 9876543210 --apply
# Preserve existing destination names and/or icons instead.
tdl forumclone --from 1234567890 --to 9876543210 --no-sync-names --no-sync-icons --apply
```

Keep the original `--all`, `--keep-author` and `--state` options, if used. General (ID 1) can be renamed when available in both topic lists, but its icon is never edited. Telegram's [editForumTopic](https://core.telegram.org/method/messages.editForumTopic) API cannot change the fallback color; a mismatch is reported but does not stop cloning. The group's profile photo is not synchronized. Edits require appropriate permissions and some emoji require Premium. If an edit fails, the run stops with an explicit error (except `TOPIC_NOT_MODIFIED`, which is harmless); use `--no-sync-names` or `--no-sync-icons` independently to skip the relevant changes. This feature applies to full forum cloning, not the separate `forward` or `upload` commands.

### Automatic lock recovery (v0.3.5)

All write modes use exclusive OS-managed file locks, shared per destination/account, plus a separate lock for remote JSON state. The operating system releases the lock on normal exit or process termination. The regular `.lock` file intentionally stays on disk; its existence alone does not mean a transfer is active. **Do not delete these files**, especially while a process is running. A second process receives an error if the lock is held. A crash may still require pending-batch recovery or restarting a local upload; automatic lock release does not resolve ambiguous sends.

Older releases used `.lock` directories without owner information. If a legacy directory remains, close all old ForumClone/TDL processes and remove only that directory once, then retry. Do not mix versions concurrently. Never delete JSON checkpoints to clear a lock. Supported native locking: Windows (LockFileEx), Linux, macOS and the listed BSD platforms (flock); use a local filesystem.

## Topic creation and local uploads (v0.2.0)

The original cloning commands remain compatible with their existing state files. `create` and explicit topic options require a forum supergroup. `upload` without topic options also supports broadcast channels, basic groups and non-forum supergroups. In a forum it defaults to General (topic 1), if available and open. Like cloning, they default to preview mode unless `--apply` is specified.

Topic titles are matched exactly and are case-sensitive. A uniquely matching topic is reused. If multiple topics have the same title, the operation stops before creating topics or sending files.

```powershell
# Create a topic and print its ID, or return the existing topic ID.
tdl forumclone create -c 9876543210 --title "Documentaries" --apply
# Force creation of another topic with the same title.
tdl forumclone create -c 9876543210 --title "Documentaries" --new --apply
# Create or reuse a topic and upload a single file.
tdl forumclone upload -c 9876543210 --title "Documentaries" -p "D:\Videos\documentary.mp4" --apply
# Upload an entire directory, including its subdirectories.
tdl forumclone upload -c 9876543210 --title "Documentaries" -p "D:\Videos" --apply
# Select a topic unambiguously by ID; 1 is General.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Videos" --apply
# Preview one topic per immediate subfolder, including empty folders.
tdl forumclone upload -c 9876543210 -p "D:\Collection" --folders-as-topics
# Apply the folder-based upload.
tdl forumclone upload -c 9876543210 -p "D:\Collection" --folders-as-topics --apply
# Upload multiple paths with eight threads per file and two concurrent files.
tdl -n my_session forumclone upload -c 9876543210 --title "Videos" -p "D:\Videos" -p "E:\Other" -t 8 -l 2 --apply
```

### Direct uploads to channels and groups (v0.3.3)

Omit `--title`, `--topic` and `--folders-as-topics` to upload straight to a channel, ordinary group or supergroup. Use the positive numeric ID from `tdl chat ls` (the existing `-100` channel prefix is also accepted). The destination must be in the account's dialogs and the account must have permission to publish. A forum defaults to General. Topic-specific options still require a forum; ordinary chats never have topics created. Private user chats are not supported.

```powershell
# Premium: automatically split at 4000 MiB, if needed.
tdl forumclone upload -c 9876543210 -p "D:\Files" --apply
# Non-Premium: split at 2000 MiB.
tdl forumclone upload -c 9876543210 -p "D:\Files" --split-size 2 --apply
# Preview before sending.
tdl forumclone upload -c 9876543210 -p "D:\Files" --split-size 2
```

All upload settings, including media classification, file order, splitting, caption and concurrency, are shared with topic uploads. For direct uploads there is no topic creation or reply-to ID. Remote cloning and forwarding retain their existing destination restrictions.

### Folder-to-topic mapping

Each immediate subfolder becomes a topic. Files in deeper subdirectories are included in that same topic, since Telegram does not support nested topics. Files directly inside the root directory are uploaded to a topic named after the root directory, or to the title specified with `--root-topic "Loose files"`.

For example:

```text
D:\Collection\               Telegram forum
  Movies\                    Movies
  TV Shows\                  TV Shows
    Season 1\                (files go into TV Shows)
  Documentaries\             Documentaries
  Music\                     Music (even if empty)
  Info.txt                   Collection
```

If the root topic name matches an immediate subfolder name, the operation stops to avoid accidentally merging content. Empty immediate subfolders also create empty topics. `--no-recursive` limits file discovery to one level within each topic.

### Creation and upload options

| Option | Description |
|---|---|
| `--title` | Exact topic title. Required for `create`; an optional alternative to `--topic` or `--folders-as-topics` for `upload`; omit all three for direct upload. |
| `--new` | `create` only: create a new topic even if another has the same title. |
| `-p`, `--path` | Local path. Repeat for multiple paths; folder mode accepts one root directory only. |
| `--topic ID` | Upload to an existing topic by ID, without title lookup. |
| `--folders-as-topics` | Create or reuse one topic per immediate subfolder. |
| `--root-topic` | Title for files directly inside the root directory. |
| `--no-recursive` | Do not scan subdirectories within each topic. |
| `-t`, `--threads` | Upload threads per file (1–32, default 4). |
| `-l`, `--limit` | Concurrent files (1–8, default 1 to preserve order). |
| `--split-size 2` / `--split-size 4` | Maximum local file/part size: 4000 MiB (4, default) or 2000 MiB (2, non-Premium). Files at or below the limit are unchanged. |
| `--caption` | Shared plain-text caption for all files. Default: empty. |
| `--photo` | Send JPEG/PNG files as photos (Telegram may recompress them). Default: upload as files. |
| `--video` | Strict video mode: validate all files before creating topics or uploading; use FFprobe if available, otherwise the built-in MP4 parser. |
| `--document` | Force generic document classification; mutually exclusive with `--video`, `--photo` and `--ffprobe`. |
| `--ffprobe` | Use FFprobe for video candidates; requires `ffprobe` in PATH. Without `--video`, failed probes fall back to documents. |
| `--notify` | Enable notifications. Uploads are silent by default. |
| `--no-progress` | Hide progress output. |
| `--delay 2s` | Delay between topic creations and upload batches (default 1 second). |
| `--apply` | Authorize changes. |

```powershell
tdl forumclone create --help
tdl forumclone upload --help
tdl forumclone version
```

### Video and document upload modes (v0.3.2)

```powershell
# Strict video upload, using FFprobe for metadata (no transcoding).
tdl forumclone upload -c 9876543210 --title "Videos" -p "D:\Videos" --video --ffprobe -l 1 -t 8 --apply
# Mixed folder: recognized videos as videos, other files as documents.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Collection" --ffprobe --apply
# Force every file to be a generic document.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Videos" --document --apply
```

Run `ffprobe -version` to check availability. FFprobe is optional unless `--ffprobe` is explicitly supplied; it is not bundled. With `--video`, all selected files must have valid video metadata, including positive duration and dimensions. Cover art is not treated as a video. A folder containing non-video files will fail preflight before topics are created or uploads start. Omit `--apply` to preview (strict mode also probes the files). For mixed folders use `--ffprobe`, optionally with `--photo` for JPEG/PNG. Candidate videos are selected by detected MIME or common video extensions; failed probes in mixed mode issue a warning and force document classification. Probes time out after 60 seconds per file.

The extension sends Telegram video attributes with the actual duration, dimensions and MIME; it requests video rather than GIF treatment for silent videos. `--document` sends the MTProto `force_file` flag and omits video attributes. FFprobe-assisted uploads mark MP4 as streamable only when the `moov` box precedes media data; this is a conservative hint, not a playback guarantee. The default built-in MP4 behavior is unchanged when no new flags are used. No files are transcoded, remuxed or modified locally. Telegram decides final classification, may generate additional server-side versions, and client playback depends on format and codec. MP4 with H.264/AAC and faststart is the safest choice; MKV, WebM and other formats are not guaranteed to play inline. These flags affect local `upload` only, not the original `tdl up` or server-side forwarding.

### Automatic binary splitting (v0.3.3)

```powershell
# Premium: split files larger than 4,194,304,000 bytes automatically (default).
tdl forumclone upload -c 9876543210 --title "Archive" -p "D:\Files" --apply
# Non-Premium: split files larger than 2,097,152,000 bytes.
tdl forumclone upload -c 9876543210 --title "Archive" -p "D:\Files" --split-size 2 --apply
# Preview the number of parts without uploading or creating topics.
tdl forumclone upload -c 9876543210 --title "Archive" -p "D:\Files" --split-size 2
```

Only `2` and `4` are accepted: 2 means 2000 MiB (2,097,152,000 bytes), and 4 means 4000 MiB (4,194,304,000 bytes). These limits correspond to 4000 or 8000 upload blocks of 512 KiB, respectively, under Telegram’s standard configuration. Choose `2` explicitly for a non-Premium account: the extension does not automatically detect or switch the subscription limit. Telegram still enforces account-specific restrictions. With `--split-size 4`, a file of 9,500,000,000 bytes named `movie.mp4` is sent as `movie.mp4.001` and `movie.mp4.002` (4,194,304,000 bytes each), and `movie.mp4.003` (1,111,392,000 bytes). A file exactly at the limit is uploaded unchanged, with its original name; no empty trailing part is generated. The same applies to any file type, including archives, ISOs and documents.

Parts are raw contiguous byte ranges streamed directly from the source file through the normal uploader. There is no transcoding, compression, temporary split file, or source modification. Each part is a generic document (`application/octet-stream`, forced file), not a standalone video or photo, even when `--video`, `--photo` or `--ffprobe` is used. Strict `--video` still validates the original file before any uploads; use the default mode or `--ffprobe` for mixed folders. Unsplit files retain their usual media handling. The normal caption, notification and thread settings apply to each part.

The default `-l 1` preserves the existing lexicographic path order. Even with `-l` greater than 1, each split file is a barrier: earlier upload batches finish first, parts are uploaded and acknowledged sequentially, and later files cannot begin until all parts finish. The configured `--delay` applies between parts and batches. Ordinary unsplit files within concurrent batches may still finish out of order. Preview shows both source-file and resulting-upload counts. The split operation is local `upload` only, including direct channel/group uploads and `--folders-as-topics`; forwarding is unchanged.

To restore the original, download all parts into the same folder and concatenate in numeric order. For example, from **Command Prompt (CMD)**, not PowerShell:

```cmd
copy /b "movie.mp4.001"+"movie.mp4.002"+"movie.mp4.003" "movie.mp4"
```

Alternatively, use 7-Zip's Combine files feature (select `.001`). The original bytes are preserved; compare SHA-256 if desired. A failed or cancelled part stops that file and later batches. Previously acknowledged parts stay in Telegram. Local uploads still have no persistent resume state, so rerunning an interrupted split file starts again at `.001` and can duplicate already published parts. No temporary files need cleanup.

### Local upload implementation and limitations

The extension uses the TDL SDK client, its connection pool, and the gotd uploader with 512 KiB chunks. It does not launch a second TDL process or open a separate session. It detects MIME types and, when MP4 metadata can be read, adds video dimensions and duration and marks the video as streamable. Files are not transcoded.

It does not reproduce every feature of `tdl up`: caption expressions, custom thumbnails, local file albums, and deletion after uploading are not supported. Oversized files are split automatically as described above; Telegram still enforces file-size, permission, and Premium restrictions.

**Local uploads do not yet have persistent transfer tracking.** Repeating `upload` reuses existing topics but uploads the files again. If interrupted or cancelled, inspect the messages already sent and retry only the remaining files. Existing cloning state is unaffected. Uploads stop after the first failed batch; other uploads already in flight may have completed.

Local files and topics are never deleted. File discovery rejects empty files, symbolic links, and invalid paths. Do not run another clone/upload instance against the same destination simultaneously. Locks are released by the operating system after exit; see Automatic lock recovery for old lock directories.

For an initial test, use a private test group, an empty topic, and two subfolders containing small files. Review the preview, execute with `--apply`, and verify the topic IDs and received files. Then test `--topic`, `--photo`, and an MP4 video. Avoid starting with an entire collection.

## Channel-to-topic and topic-to-topic forwarding

The `forward` subcommand migrates a broadcast channel, non-forum supergroup or one selected topic of a forum into a single topic of an existing forum supergroup. Both chats must be in the authenticated account's dialog list. For a forum source, `--from-topic ID` is required; use `1` for General. Use the existing clone mode to migrate the entire forum. Numeric chat IDs from `tdl chat ls` (including `-100` IDs) are supported; topic IDs are positive message IDs. The source and destination may be the same forum if their topic IDs differ.

```powershell
# Preview and list every selected file, without creating or sending anything.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "My channel" --list
# Create or reuse the topic and forward the files.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "My channel" --apply
# Use the source channel's title automatically.
tdl forumclone forward --from 1234567890 --to 9876543210 --auto-title --apply
# Migrate multiple channels into separate topics (processed sequentially).
tdl forumclone forward --from 111111111 --from 222222222 --to 9876543210 --auto-title --apply
# Forward to an existing topic by ID (1 = General).
tdl forumclone forward --from 1234567890 --to 9876543210 --topic 150 --apply
# Select MP4 and MKV files of at least 100 MiB, list them and forward them.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Videos" --filter "mp4,mkv" --min-size 104857600 --list --apply
# Include text and retain attribution; use these same options on later runs.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Archive" --all --keep-author --apply
# Forward filenames beginning with "fiesta" (case-insensitive).
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Parties" --match "fiesta*" --apply
# Preview several filename patterns, excluding previews and trailers.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Selection" --match "fiesta*.mp4" --match "trip*.mkv" --exclude "*preview*" --exclude "*trailer*" --list-all
# Inventory the full history even after a previous forwarding run.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "My channel" --list-all
# Preview the exact publication order of matching files in source topic 42.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --title "Parties" --match "fiesta*" --sort name --list-all
# Create/reuse the destination topic and forward in natural filename order.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --title "Parties" --match "fiesta*" --sort name --apply
# Forward between different topics in the same forum.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 1234567890 --topic 150 --sort date --apply
# Use the source topic's title in a different forum.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --auto-title --apply
```

### Forward options

| Option | Description |
|---|---|
| `--from ID` | Numeric source channel or supergroup ID; repeat for several non-forum sources. |
| `--from-topic ID` | Select one topic in a source forum (1 = General). Requires exactly one source. |
| `--sort date`, `--sort name` | Original publication order (default) or natural, case-insensitive filename order. |
| `--to ID` | Destination supergroup with topics enabled. |
| `--title TITLE` | Create or reuse an exact, case-sensitive unique topic title. |
| `--auto-title` | Use each source channel or selected topic title; required for multiple sources. Duplicate source titles are rejected. |
| `--topic ID` | Select an existing topic unambiguously, instead of a title. |
| `--new` | Create a separate topic on the first run, even if its title already exists. Repeated runs with the same options resume that topic. |
| `--list` | Print selected message IDs, byte sizes, types and file names, including when combined with `--apply`. By default selection starts after the saved checkpoint. |
| `--list-all` | Preview the entire matching history, ignoring the checkpoint; cannot be combined with `--apply`. |
| `--filter EXT,EXT` | Case-insensitive comma-separated filename extensions (leading dots optional). |
| `--match GLOB` | Include filenames matching at least one glob (repeatable, case-insensitive). |
| `--exclude GLOB` | Exclude filenames matching any glob (repeatable, case-insensitive; overrides inclusion). |
| `--min-size BYTES`, `--max-size BYTES` | Inclusive byte limits; zero disables that limit. Unknown sizes are excluded when a size limit is active. |
| `--all` | Include ordinary text and other message types; incompatible with file filters. |
| `--keep-author` | Retain forwarding attribution; otherwise drop it. |
| `--batch N` | Maximum ordinary messages per request in date mode (1–100, default 50). Name mode sends individual ordinary messages; neither mode splits albums by this limit. |
| `--delay 2s` | Pause between writes (default 1s). |
| `--state FILE` | Custom progress JSON, single source only. |
| `--retry-pending`, `--accept-pending` | Resolve an ambiguous batch after manual verification; single source only, requires `--apply`. |
| `--apply` | Actually create and forward. Without it, no Telegram writes occur. |

Choose exactly one of `--title`, `--auto-title` or `--topic`. With multiple sources, run sequentially using `--auto-title`; each source has its own checkpoint. Use distinct titles or `--new` if existing destination topics should not be reused. The operation stops if the source and destination topics are identical, an exact title is ambiguous, a mapped topic is missing or closed, or the source disallows forwarding. Same-chat forwarding requires `--from-topic` and a different destination topic. For multiple sources, `--from-topic` is not supported. Earlier sources may already have completed if a later one fails.

Files are Telegram photos and documents (videos, audio, archives, etc.). No file payloads are downloaded. Photos use a synthetic `.jpg` filename and unknown size (`-1`); unnamed documents use a synthetic name without an extension. Filename filters cannot match unnamed documents by MIME type. Filters select individual messages, so a partially matching album may contain only its selected members. Complete selected albums are forwarded together in ascending message ID order internally, even when using filename sorting. Captions are carried by Telegram's native forwarding. `--all` may encounter message types that Telegram refuses to forward; protected content is never bypassed. The scan lists metadata in memory, not file contents.

### Filename wildcards (v0.3.1)

Patterns match the entire displayed filename, not captions or directory paths. `*` matches zero or more characters, `?` matches one character, and `[0-9]` matches a character range. Use `fiesta*` for a prefix, `*fiesta*` for a substring, `*.mp4` for a suffix, and `fiesta*.mp4` to combine both. Quote patterns in PowerShell/CMD. To specify several patterns, repeat the flag; commas are literal filename characters, not separators. The include patterns are ORed, exclusions always take precedence, and extension and size filters must also match. With no `--match`, all filenames are eligible before exclusions and other filters. A backslash escapes the next character in a glob. Patterns are validated before connecting to Telegram. Synthetic photo/document names are the same names shown in the inventory.

Existing v0.3.0 forwarding states are compatible if no glob filters are added. Pattern order, duplicate patterns and letter case do not change the stored scope; changing the actual pattern set does. An existing checkpoint rejects changed patterns instead of silently resuming a different selection or creating duplicates. For a different selection, choose a distinct destination topic (and a new state if needed); do not reuse an old checkpoint or delete it to resume.

### Publication order

`--sort date` (default) uses ascending Telegram message IDs, i.e. original publication order. `--sort name` sorts the selected file names naturally, ignoring case and comparing ASCII digit runs numerically (e.g. `fiesta2.mp4` before `fiesta10.mp4`). Leading zeros are ignored for numeric comparison; equivalent names are resolved by ascending message ID. This is not locale-specific collation. Text without a filename follows named media. Albums are indivisible and are placed by their naturally smallest selected filename, with their internal original order preserved. Therefore a mixed-name album can be an exception to strictly alphabetical ordering of individual files.

Name mode sends each ordinary message in a separate acknowledged request, or an entire selected album in one request. This prevents a server-side ID sort from undoing the desired publication order but may be slower, particularly with the default one-second `--delay`. `--list` and `--list-all` show the planned send order. Incremental runs append new files in the requested order; they cannot insert them among messages already published. A running name-order window is fixed at the highest selected ID of its initial scan: later messages are deferred until the next run. Resume with `--sort name` until that window finishes. For a consistent snapshot, avoid edits, deletions and concurrent album uploads while copying.

### Forward progress and recovery

Use the **same** source, `--from-topic` (if applicable), destination, topic selector, `--new`, `--all`, `--keep-author` and filters when resuming. Keep the same `--sort` while a name-order window or pending batch is active. You may change the order for subsequent new messages once it is complete. The default JSON is stored under the extension data directory and named `forward-<account>-<source>-<destination>-<selector-hash>.json`. The source topic ID is included in the scope and selector hash when present; existing channel checkpoints are compatible. The actual destination topic ID is remembered, including after a rename. Do not switch from `--title` to `--topic`, change `--new`, or delete the checkpoint to resume; a new selector or custom state can start a separate migration and duplicate messages. A different filter or attribution option on an existing state is rejected. Use a separate destination and state if intentionally performing another migration.

The JSON records `target_topic`, `last_message`, `seed`, `creating_topic` and `pending_batch`. Before each send a pending batch is saved. In date mode the checkpoint advances after Telegram acknowledges all IDs. In name mode, `name_window` stores the upper ID boundary and `name_done` records individually acknowledged IDs, preventing high IDs sent first from skipping older unsent messages; after the full window finishes, these fields are cleared and `last_message` advances. Do not edit these fields to resume. If a batch is ambiguous, verify the destination manually. If every message arrived, repeat the original single-source command with `--accept-pending --apply`; if none arrived, use `--retry-pending --apply`. A partial delivery needs manual reconciliation; no automatic retry is assumed safe indefinitely.

If `creating_topic` is `true`, inspect the destination before retrying. Back up the JSON first. If creation succeeded, set `target_topic` to the confirmed new ID and `creating_topic` to `false`; if you confirm it did not occur, set only `creating_topic` to `false` and rerun. Do not change the seed. See Automatic lock recovery for legacy `.lock` directories; do not remove regular lock files. Do not run clone/upload/forward concurrently against the same group. The first run may create an empty topic if no files match. Later runs only append newer selected message IDs (sorted within each run); they do not sync edits or deletions. The initial scan may take time on large channels.

## Cloning state and recovery

The extension prints the path to its JSON progress file. By default, it is stored in the extension's data directory and identified by the account and source/destination chat IDs. It does not contain media or session keys.

The `topics` map associates each source topic ID with its destination ID. Unlike local creation and upload modes, cloning does not automatically reuse topics with matching names, since they may represent different topics. General maps to ID 1. If a mapped topic has been deleted, the extension stops instead of creating a replacement that might omit previously copied files.

The `last_message` checkpoint advances only after the IDs of all messages in the batch have been confirmed. A pending batch is recorded **before** sending. Following an interruption or ambiguous response, the extension does not retry automatically, to avoid duplicates.

Inspect the source IDs in `pending_batch.ids` and the destination topic:

- If every message was sent, use `--accept-pending --apply`.
- If no messages were sent, use `--retry-pending --apply`.
- If only some were sent, verify and resolve the discrepancy manually before continuing. Telegram does not guarantee indefinite deduplication.

Do not delete the state file to resume cloning.

If `creating_topic` is nonzero, a failure or interruption occurred during topic creation. Stop the extension, back up the JSON file, and inspect the destination. If the topic was created, add the source-to-destination ID pair to the `topics` map and set `creating_topic` to `0`. If you confirm it was not created, only reset `creating_topic` to `0` and rerun. Do not guess the destination ID if the response was lost. See Automatic lock recovery for legacy `.lock` directories.

## Design and limitations

- Topics are enumerated with pagination and created in ascending source ID order. The extension attempts to preserve names, colors, and custom emoji. Telegram may require Premium for certain icons. On incremental runs, existing names and custom emoji are synchronized by default; existing fallback colors cannot be edited. If an emoji is rejected, the extension stops instead of silently substituting another icon.
- General can synchronize its topic name, but retains its icon and other configuration. Pinned messages, visual topic ordering by activity, permissions, members, closed/hidden states, and group settings are not replicated. Service messages, original reply relationships, reactions, original sending dates, subsequent edits, and deletions are not preserved.
- The global message history is read in pages. Messages are classified using their topic headers, kept in ascending ID order, and grouped into albums. If an unknown topic or interleaved album is detected, the extension stops before sending instead of guessing. Preview counts do not guarantee that the server will accept every forward. Keep the source stable during initial migration: an album posted concurrently could be split across runs. Test General, multiple topics, replies, and an album spanning a pagination boundary.
- Media-only mode includes Telegram photos and documents (videos, voice messages, audio, regular files, etc.). Link previews and some special content types are excluded. Use `--all` to attempt forwarding other ordinary messages. There is no conversion or download/re-upload fallback. Protected content causes the operation to stop; restrictions are not bypassed.
- History scanning can take time. Selected message IDs and a set of seen IDs are kept in memory, not the media itself. This is not a real-time replicator: later runs append new messages based on source IDs.
- Do not use another client with the same TDL session concurrently; Telegram may invalidate duplicate sessions. The extension does not request or print credentials.

## Recommended functional test

1. Create two private test supergroups with Topics enabled.
2. In the source group, create two topics (one empty), add a photo to General, and post a document with a caption and an album in another topic.
3. Run a preview, check names and IDs, then run with `--apply`.
4. Verify destination topics, files, captions, and albums. Repeat the command and check for duplicates.
5. Add another document to the source and rerun. Confirm that only the new document is forwarded.

## API references

- [TDL extension documentation](https://docs.iyear.me/tdl/guide/extensions/)
- [TDL extension template](https://github.com/iyear/tdl-extension-template)
- [Telegram forum API](https://core.telegram.org/api/forum)
- [Telegram messages.forwardMessages](https://core.telegram.org/method/messages.forwardMessages)
- [gotd/td v0.140.0 Telegram API bindings](https://github.com/gotd/td/tree/v0.140.0/tg)

## Credits and license

ForumClone is an independent, community-developed extension; it is not an official TDL product or a fork of TDL. Thanks to [iyear](https://github.com/iyear) and the [TDL contributors](https://github.com/iyear/tdl) for the toolkit and extension SDK, and to the [gotd contributors](https://github.com/gotd/td) for the MTProto library.

ForumClone is licensed under the [GNU Affero General Public License, version 3 (AGPL-3.0)](LICENSE), consistent with the TDL SDK's license. Third-party components retain their own licenses and copyright notices. When redistributing binaries, provide the corresponding source for that build, including the applicable dependency source, build scripts and license notices, in accordance with their licenses. The software is provided without warranty.
