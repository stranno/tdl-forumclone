# tdl-forumclone v0.2.0 (experimental)

**English** | [Español](README.es.md)

A native [TDL](https://github.com/iyear/tdl) extension for recreating the topics of a Telegram forum supergroup in another group and forwarding their media using the existing TDL session and MTProto. It can also create individual topics, upload local files, and automatically create topics from local folders.

No Telethon, bot, or additional Telegram login is required. Remote cloning does not download media to your computer. Written in Go, using `tdl/extension` v0.20.4 and `gotd/td` v0.140.0.

**Status:** Experimental. All 13 local logic tests (6 original and 7 new) passed with Go 1.23.2. The user has confirmed successful compilation through GitHub Actions and reported that v0.2.0 appears to work correctly. Full live Telegram coverage has not been independently verified. Building requires Go 1.25.8 or later and access to dependencies. Test with small groups you administer and content you have permission to copy.

## Features

- Clone forum topics, including empty topics, and forward their media without downloading it locally.
- Preserve topic names, icon colors, and custom emoji when Telegram permits.
- Forward messages with or without the original forward attribution.
- Preserve captions, albums, and chronological message order within each topic.
- Resume remote cloning and copy newly added messages using persistent state.
- Create individual topics or reuse existing topics by exact title.
- Upload local files and folders, with automatic topic creation from subfolders.
- Configure upload threads, concurrency, captions, and notifications.
- Preview operations without making changes; `--apply` is required to write to Telegram.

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
| `--apply` | Authorize changes. Without it, no topics are created and no messages are sent. |
| `--topics-only` | Skip history scanning and message forwarding. |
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

## Topic creation and local uploads (v0.2.0)

The original cloning commands remain compatible with their existing state files. The new modes require only one destination supergroup with Topics enabled. Like cloning, they default to preview mode unless `--apply` is specified.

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
| `--title` | Exact topic title. Required for `create`; an alternative to `--topic` or `--folders-as-topics` for `upload`. |
| `--new` | `create` only: create a new topic even if another has the same title. |
| `-p`, `--path` | Local path. Repeat for multiple paths; folder mode accepts one root directory only. |
| `--topic ID` | Upload to an existing topic by ID, without title lookup. |
| `--folders-as-topics` | Create or reuse one topic per immediate subfolder. |
| `--root-topic` | Title for files directly inside the root directory. |
| `--no-recursive` | Do not scan subdirectories within each topic. |
| `-t`, `--threads` | Upload threads per file (1–32, default 4). |
| `-l`, `--limit` | Concurrent files (1–8, default 1 to preserve order). |
| `--caption` | Shared plain-text caption for all files. Default: empty. |
| `--photo` | Send JPEG/PNG files as photos (Telegram may recompress them). Default: upload as files. |
| `--notify` | Enable notifications. Uploads are silent by default. |
| `--no-progress` | Hide progress output. |
| `--delay 2s` | Delay between topic creations and upload batches (default 1 second). |
| `--apply` | Authorize changes. |

```powershell
tdl forumclone create --help
tdl forumclone upload --help
tdl forumclone version
```

### Local upload implementation and limitations

The extension uses the TDL SDK client, its connection pool, and the gotd uploader with 512 KiB chunks. It does not launch a second TDL process or open a separate session. It detects MIME types and, when MP4 metadata can be read, adds video dimensions and duration and marks the video as streamable. Files are not transcoded.

It does not reproduce every feature of `tdl up`: caption expressions, custom thumbnails, local file albums, and deletion after uploading are not supported. Telegram enforces file-size, permission, and Premium restrictions.

**Local uploads do not yet have persistent transfer tracking.** Repeating `upload` reuses existing topics but uploads the files again. If interrupted or cancelled, inspect the messages already sent and retry only the remaining files. Existing cloning state is unaffected. Uploads stop after the first failed batch; other uploads already in flight may have completed.

Local files and topics are never deleted. File discovery rejects empty files, symbolic links, and invalid paths. Do not run another clone/upload instance against the same destination simultaneously. If an interrupted create/upload operation leaves a `local-<account>-<group>.lock` directory in the extension's data directory, remove only that directory after verifying that no other process is active.

For an initial test, use a private test group, an empty topic, and two subfolders containing small files. Review the preview, execute with `--apply`, and verify the topic IDs and received files. Then test `--topic`, `--photo`, and an MP4 video. Avoid starting with an entire collection.

## Cloning state and recovery

The extension prints the path to its JSON progress file. By default, it is stored in the extension's data directory and identified by the account and source/destination chat IDs. It does not contain media or session keys.

The `topics` map associates each source topic ID with its destination ID. Unlike local creation and upload modes, cloning does not automatically reuse topics with matching names, since they may represent different topics. General maps to ID 1. If a mapped topic has been deleted, the extension stops instead of creating a replacement that might omit previously copied files.

The `last_message` checkpoint advances only after the IDs of all messages in the batch have been confirmed. A pending batch is recorded **before** sending. Following an interruption or ambiguous response, the extension does not retry automatically, to avoid duplicates.

Inspect the source IDs in `pending_batch.ids` and the destination topic:

- If every message was sent, use `--accept-pending --apply`.
- If no messages were sent, use `--retry-pending --apply`.
- If only some were sent, verify and resolve the discrepancy manually before continuing. Telegram does not guarantee indefinite deduplication.

Do not delete the state file to resume cloning.

If `creating_topic` is nonzero, a failure or interruption occurred during topic creation. Stop the extension, back up the JSON file, and inspect the destination. If the topic was created, add the source-to-destination ID pair to the `topics` map and set `creating_topic` to `0`. If you confirm it was not created, only reset `creating_topic` to `0` and rerun. Do not guess the destination ID if the response was lost. If the process terminated without releasing its `.lock` directory, remove only that directory after confirming no other process is active.

## Design and limitations

- Topics are enumerated with pagination and created in ascending source ID order. The extension attempts to preserve names, colors, and custom emoji. Telegram may require Premium for certain icons. If an emoji is rejected, the extension stops instead of silently substituting another icon.
- General retains the destination group's name and configuration. Pinned messages, visual topic ordering by activity, permissions, members, closed/hidden states, and group settings are not replicated. Service messages, original reply relationships, reactions, original sending dates, subsequent edits, and deletions are not preserved.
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
