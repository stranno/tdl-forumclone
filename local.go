package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gabriel-vasile/mimetype"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/iyear/tdl/core/dcpool"
	"github.com/iyear/tdl/core/logctx"
	"github.com/iyear/tdl/core/tclient"
	"github.com/iyear/tdl/core/util/mediautil"
	"github.com/iyear/tdl/extension"
)

type pathFlags []string

func (p *pathFlags) String() string { return strings.Join(*p, ", ") }
func (p *pathFlags) Set(s string) error {
	if s == "" {
		return errors.New("empty path")
	}
	*p = append(*p, s)
	return nil
}

type localOptions struct {
	chat, title, rootTitle, caption                                  string
	paths                                                            pathFlags
	topic, threads, limit                                            int
	folders, apply, newTopic, noRecursive, photo, notify, noProgress bool
	delay                                                            time.Duration
	video, document, ffprobe                                         bool
	probePath                                                        string
	splitGB                                                          int
	splitLimit                                                       int64
}

func localCommand(mode string, args []string) error {
	var o localOptions
	f := flag.NewFlagSet(mode, flag.ContinueOnError)
	f.StringVar(&o.chat, "c", "", "destination chat numeric ID (forum required for create/topic options)")
	f.StringVar(&o.chat, "chat", "", "destination chat numeric ID (forum required for create/topic options)")
	f.StringVar(&o.title, "title", "", "topic title (exact match)")
	f.BoolVar(&o.apply, "apply", false, "perform writes; otherwise preview only")
	f.DurationVar(&o.delay, "delay", time.Second, "pause between topic creations and upload batches")
	if mode == "create" {
		f.BoolVar(&o.newTopic, "new", false, "always create a new topic, even if the name exists")
	}
	if mode == "upload" {
		f.Var(&o.paths, "p", "file or directory (repeatable)")
		f.Var(&o.paths, "path", "file or directory (repeatable)")
		f.IntVar(&o.topic, "topic", 0, "existing topic ID instead of title")
		f.BoolVar(&o.folders, "folders-as-topics", false, "one topic per immediate subfolder")
		f.StringVar(&o.rootTitle, "root-topic", "", "topic for loose files in root (default: root folder name)")
		f.BoolVar(&o.noRecursive, "no-recursive", false, "do not scan nested folders")
		f.IntVar(&o.threads, "threads", 4, "parallel chunks per file (1-32)")
		f.IntVar(&o.threads, "t", 4, "parallel chunks per file (1-32)")
		f.IntVar(&o.limit, "limit", 1, "simultaneous file uploads (1-8)")
		f.IntVar(&o.limit, "l", 1, "simultaneous file uploads (1-8)")
		f.StringVar(&o.caption, "caption", "", "plain text caption for each file")
		f.BoolVar(&o.photo, "photo", false, "upload supported JPEG/PNG images as photos (may be recompressed)")
		f.BoolVar(&o.video, "video", false, "require every file to be a video; use ffprobe if available")
		f.BoolVar(&o.document, "document", false, "force every file to be sent as a document")
		f.BoolVar(&o.ffprobe, "ffprobe", false, "use ffprobe for video metadata (requires ffprobe in PATH)")
		f.IntVar(&o.splitGB, "split-size", 4, "split larger files into parts of 4 or 2 decimal GB")
		f.BoolVar(&o.notify, "notify", false, "send notifications (default silent)")
		f.BoolVar(&o.noProgress, "no-progress", false, "hide periodic transfer progress")
	}
	f.Usage = func() {
		fmt.Fprintf(f.Output(), "Usage: tdl forumclone %s -c CHAT [flags]\n", mode)
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || o.chat == "" || o.delay < 0 {
		f.Usage()
		return errors.New("invalid arguments")
	}
	dst, err := rawID(o.chat)
	if err != nil {
		return err
	}
	var plans []topicPlan
	if mode == "create" {
		if err = validTitle(o.title); err != nil {
			return err
		}
		plans = []topicPlan{{Title: o.title}}
	} else {
		if len(o.paths) == 0 || o.threads < 1 || o.threads > 32 || o.limit < 1 || o.limit > 8 || o.topic < 0 || !utf8.ValidString(o.caption) || utf8.RuneCountInString(o.caption) > 1024 {
			return errors.New("invalid upload options; use upload --help")
		}
		o.splitLimit, err = splitByteLimit(o.splitGB)
		if err != nil {
			return err
		}
		if err := validateMediaFlags(o.video, o.document, o.photo, o.ffprobe); err != nil {
			return err
		}
		if o.video || o.ffprobe {
			o.probePath, err = exec.LookPath("ffprobe")
			if err != nil && o.ffprobe {
				return fmt.Errorf("--ffprobe requires ffprobe in PATH: %w", err)
			}
			if err != nil {
				o.probePath = ""
			}
		}
		if o.folders {
			if o.title != "" || o.topic != 0 || len(o.paths) != 1 {
				return errors.New("--folders-as-topics requires exactly one -p and no --title/--topic")
			}
			plans, err = planFolders(o.paths[0], !o.noRecursive, o.rootTitle)
		} else {
			if o.rootTitle != "" || (o.title != "" && o.topic != 0) {
				return errors.New("--title and --topic are mutually exclusive; --root-topic requires --folders-as-topics")
			}
			if o.title != "" {
				if err = validTitle(o.title); err != nil {
					return err
				}
			}
			var files []localFile
			files, err = collectFiles(o.paths, !o.noRecursive)
			if err == nil && len(files) == 0 {
				return errors.New("no files found")
			}
			plans = []topicPlan{{Title: o.title, ID: o.topic, Files: files}}
		}
		if err != nil {
			return err
		}
	}
	extension.New(extension.Options{})(func(ctx context.Context, e *extension.Extension) error { return runLocal(ctx, e, dst, mode, o, plans) })
	return nil
}

func singleForum(ctx context.Context, api *tg.Client, id int64) (*tg.InputPeerChannel, error) {
	for _, folder := range []int{0, 1} {
		it := dialogs.NewQueryBuilder(api).GetDialogs().FolderID(folder).BatchSize(100).Iter()
		for it.Next(ctx) {
			p, ok := it.Value().Peer.(*tg.InputPeerChannel)
			if !ok || p.ChannelID != id {
				continue
			}
			r, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}})
			if err != nil {
				return nil, err
			}
			for _, raw := range r.GetChats() {
				if c, ok := raw.(*tg.Channel); ok && c.ID == id && c.Forum && c.Megagroup {
					fmt.Printf("Destination: %q (%d)\n", c.Title, id)
					return p, nil
				}
			}
			return nil, fmt.Errorf("group %d is not an accessible supergroup forum", id)
		}
		if err := it.Err(); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("group %d not found in account dialogs", id)
}

// Direct uploads may target an ordinary group, channel, or the General
// topic of a forum. Resolve only group/channel dialogs, never users.
func uploadDestination(ctx context.Context, api *tg.Client, id int64) (tg.InputPeerClass, bool, error) {
	var found tg.InputPeerClass
	for _, folder := range []int{0, 1} {
		it := dialogs.NewQueryBuilder(api).GetDialogs().FolderID(folder).BatchSize(100).Iter()
		for it.Next(ctx) {
			switch p := it.Value().Peer.(type) {
			case *tg.InputPeerChannel:
				if p.ChannelID != id {
					continue
				}
				if _, ok := found.(*tg.InputPeerChat); ok {
					return nil, false, fmt.Errorf("ambiguous group/channel ID %d", id)
				}
				found = p
			case *tg.InputPeerChat:
				if p.ChatID != id {
					continue
				}
				if _, ok := found.(*tg.InputPeerChannel); ok {
					return nil, false, fmt.Errorf("ambiguous group/channel ID %d", id)
				}
				found = p
			}
		}
		if err := it.Err(); err != nil {
			return nil, false, err
		}
	}
	switch p := found.(type) {
	case *tg.InputPeerChat:
		fmt.Printf("Destination: group %d\n", id)
		return p, false, nil
	case *tg.InputPeerChannel:
		r, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: p.ChannelID, AccessHash: p.AccessHash}})
		if err != nil {
			return nil, false, err
		}
		for _, raw := range r.GetChats() {
			if c, ok := raw.(*tg.Channel); ok && c.ID == id && (c.Broadcast || c.Megagroup) {
				fmt.Printf("Destination: %q (%d)\n", c.Title, id)
				return p, c.Forum && c.Megagroup, nil
			}
		}
	}
	return nil, false, fmt.Errorf("group/channel %d not found in account dialogs", id)
}
func freshRandomID() (int64, error) {
	var b [8]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return 0, err
		}
		if id := int64(binary.LittleEndian.Uint64(b[:])); id != 0 {
			return id, nil
		}
	}
}
func waitLocal(ctx context.Context, d time.Duration) error {
	if d == 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func runLocal(ctx context.Context, e *extension.Extension, dst int64, mode string, o localOptions, plans []topicPlan) error {
	api := e.Client().API()
	var dp tg.InputPeerClass
	var forum bool
	var err error
	if mode == "create" || o.folders || o.title != "" || o.topic != 0 {
		dp, err = singleForum(ctx, api, dst)
		forum = true
	} else {
		dp, forum, err = uploadDestination(ctx, api, dst)
	}
	if err != nil {
		return err
	}
	// Omitted topic options mean direct delivery (General in a forum).
	direct, implicitTopic, err := localUploadRoute(mode, o.title, o.topic, o.folders, forum)
	if err != nil {
		return err
	}
	if implicitTopic != 0 {
		plans[0].ID = implicitTopic
	}
	// Lock all local create/upload operations for this group/account, including
	// the name lookup, so concurrent runs cannot both create the same topic.
	if o.apply {
		self, err := e.Client().Self(ctx)
		if err != nil {
			return err
		}
		lock := filepath.Join(e.Config().DataDir, fmt.Sprintf("local-%d-%d.lock", self.ID, dst))
		if err = os.MkdirAll(filepath.Dir(lock), 0700); err != nil {
			return err
		}
		if err = os.Mkdir(lock, 0700); err != nil {
			return fmt.Errorf("cannot acquire %s: %w", lock, err)
		}
		defer os.Remove(lock)
	}
	known := map[int]*tg.ForumTopic{}
	if forum {
		channel, ok := dp.(*tg.InputPeerChannel)
		if !ok {
			return errors.New("forum destination is not a channel peer")
		}
		known, err = topics(ctx, api, channel)
		if err != nil {
			return err
		}
	}
	choices := make([]topicChoice, 0, len(known))
	for _, t := range known {
		choices = append(choices, topicChoice{t.ID, t.Title, t.Closed})
	}
	count := 0
	var size, posts int64
	for i := range plans {
		p := &plans[i]
		if direct {
			p.Title = "Direct upload"
		} else if p.ID != 0 {
			t, ok := known[p.ID]
			if !ok {
				return fmt.Errorf("unknown topic ID %d", p.ID)
			}
			p.Title = t.Title
			if t.Closed && len(p.Files) > 0 {
				return fmt.Errorf("topic %d %q is closed", t.ID, t.Title)
			}
		} else if !o.newTopic {
			c, err := selectTopic(p.Title, choices)
			if err != nil {
				return err
			}
			p.ID = c.ID
			if c.Closed && len(p.Files) > 0 {
				return fmt.Errorf("topic %d %q is closed", c.ID, c.Title)
			}
		}
		var label string
		if direct {
			label = "DIRECT"
		} else if p.ID == 0 {
			label = "NEW"
		} else {
			label = fmt.Sprint(p.ID)
		}
		fmt.Printf("  %s  %q  (%d files)\n", label, p.Title, len(p.Files))
		count += len(p.Files)
		for _, f := range p.Files {
			size += f.Size
			parts := uploadPartCount(f.Size, o.splitLimit)
			posts += parts
			if parts > 1 {
				fmt.Printf("    Split: %q -> %d documents (max %d bytes each)\n", f.Path, parts, o.splitLimit)
			}
		}
	}
	if direct {
		fmt.Printf("Plan: direct upload, %d source files, %d uploads, %.2f MiB\n", count, posts, float64(size)/1048576)
	} else {
		fmt.Printf("Plan: %d topics, %d source files, %d uploads, %.2f MiB\n", len(plans), count, posts, float64(size)/1048576)
	}
	// Strict video mode validates every file before creating topics or uploading.
	// Cache only small metadata records, not the contents of the files.
	prepared := make(map[string]localMedia)
	if mode == "upload" && o.video {
		for _, p := range plans {
			for _, file := range p.Files {
				if err := ctx.Err(); err != nil {
					return err
				}
				f, err := os.Open(file.Path)
				if err != nil {
					return err
				}
				m, err := inspectLocalMedia(ctx, f, file, o)
				f.Close()
				if err != nil {
					return fmt.Errorf("%s: %w", file.Path, err)
				}
				prepared[file.Path] = m
				fmt.Printf("  Video: %q (%dx%d, %.3fs, %s)\n", file.Path, m.video.Width, m.video.Height, m.video.Duration, m.mime)
				if file.Size > o.splitLimit {
					fmt.Println("    Oversized video: parts will be sent as binary documents.")
				}
			}
		}
	}
	if !o.apply {
		fmt.Println("Preview only. Use --apply to execute.")
		return nil
	}
	// All titles and routing have been checked before any writes.
	for i := range plans {
		p := &plans[i]
		if direct {
			continue
		}
		if p.ID != 0 {
			fmt.Printf("Existing topic %d %q\n", p.ID, p.Title)
			continue
		}
		rid, err := freshRandomID()
		if err != nil {
			return err
		}
		u, err := api.MessagesCreateForumTopic(ctx, &tg.MessagesCreateForumTopicRequest{Peer: dp.(*tg.InputPeerChannel), Title: p.Title, RandomID: rid})
		if err != nil {
			return fmt.Errorf("create %q: %w; inspect destination before retrying", p.Title, err)
		}
		p.ID = createdID(u, rid)
		if p.ID <= 1 {
			return fmt.Errorf("creation of %q returned no confirmed ID; inspect destination before retrying", p.Title)
		}
		fmt.Printf("Created topic %d %q\n", p.ID, p.Title)
		if err = waitLocal(ctx, o.delay); err != nil {
			return err
		}
	}
	if mode == "create" || count == 0 {
		return nil
	}
	// Reuse the same DC pool and gotd chunk uploader used by TDL's upload
	// implementation. Do not launch a second TDL process (storage lock).
	ctx = logctx.With(ctx, e.Log())
	pool := dcpool.NewPool(e.Client(), e.Config().Pool, tclient.NewDefaultMiddlewares(ctx, 0)...)
	defer pool.Close()
	rpc := pool.Default(ctx)
	done := 0
	for _, p := range plans {
		for start := 0; start < len(p.Files); {
			end := uploadBatchEnd(p.Files, start, o.limit, o.splitLimit)
			// Wait for every in-flight job before reporting failures; no hidden errors.
			results := make([]error, end-start)
			var wg sync.WaitGroup
			for j := start; j < end; j++ {
				j := j
				wg.Add(1)
				go func() { defer wg.Done(); results[j-start] = uploadLocal(ctx, rpc, dp, p.ID, p.Files[j], o, prepared) }()
			}
			wg.Wait()
			var failed []error
			for i, err := range results {
				if err != nil {
					failed = append(failed, fmt.Errorf("%s: %w", p.Files[start+i].Path, err))
				} else {
					done++
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("%d/%d source files fully confirmed; stopped (inspect destination for any completed parts before retrying): %w", done, count, errors.Join(failed...))
			}
			if err := waitLocal(ctx, o.delay); err != nil {
				return err
			}
			start = end
		}
	}
	fmt.Printf("Done: %d/%d source files fully confirmed (%d uploads).\n", done, count, posts)
	return nil
}

type uploadProgress struct {
	mu      sync.Mutex
	last    time.Time
	max     int64
	enabled bool
}

func (p *uploadProgress) Chunk(ctx context.Context, s uploader.ProgressState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !p.enabled {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.Uploaded <= p.max {
		return nil
	}
	p.max = s.Uploaded
	if s.Total > 0 && (time.Since(p.last) >= 2*time.Second || s.Uploaded == s.Total) {
		fmt.Printf("  %s: %.1f%% (%d/%d bytes)\n", s.Name, 100*float64(s.Uploaded)/float64(s.Total), s.Uploaded, s.Total)
		p.last = time.Now()
	}
	return nil
}

type localMedia struct {
	mime      string
	video     *videoInfo
	forceFile bool
}

func inspectLocalMedia(ctx context.Context, f *os.File, planned localFile, o localOptions) (localMedia, error) {
	info, err := f.Stat()
	if err != nil {
		return localMedia{}, err
	}
	if !info.Mode().IsRegular() || info.Size() != planned.Size || info.ModTime().UnixNano() != planned.ModTime {
		return localMedia{}, errors.New("file changed since preview")
	}
	mime, err := mimetype.DetectReader(f)
	if err != nil {
		return localMedia{}, err
	}
	m := localMedia{mime: mime.String()}
	if o.document {
		m.forceFile = true
		return m, nil
	}
	if o.probePath != "" && (o.video || videoCandidate(planned.Path, m.mime)) {
		v, err := probeVideo(ctx, o.probePath, planned.Path, m.mime)
		if err == nil {
			v.Streaming = v.MIME == "video/mp4" && mp4FastStart(f, info.Size())
			m.mime = v.MIME
			m.video = &v
			return m, nil
		}
		if ctx.Err() != nil {
			return m, ctx.Err()
		}
		if o.video {
			return m, err
		}
		fmt.Printf("Warning: %q: %v; sending as document\n", planned.Path, err)
		m.forceFile = true
		return m, nil
	}
	if mediautil.IsVideo(m.mime) {
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return m, err
		}
		if dur, w, h, e := mediautil.GetMP4Info(f); e == nil && w > 0 && h > 0 && (!o.video || dur > 0) {
			m.video = &videoInfo{Duration: float64(dur), Width: int(w), Height: int(h), MIME: m.mime, Streaming: true}
		}
	}
	if o.video && m.video == nil {
		return m, errors.New("cannot read video metadata; install ffprobe in PATH and retry with --video --ffprobe")
	}
	return m, nil
}

func checkLocalFile(f *os.File, planned localFile) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != planned.Size || info.ModTime().UnixNano() != planned.ModTime {
		return errors.New("file changed since preview or during transfer")
	}
	return nil
}

func uploadLocal(ctx context.Context, rpc *tg.Client, dp tg.InputPeerClass, topic int, planned localFile, o localOptions, prepared map[string]localMedia) error {
	f, err := os.Open(planned.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := checkLocalFile(f, planned); err != nil {
		return err
	}

	// Binary fragments are never playable videos or photos. Avoid probing them
	// (strict video mode already validated the original during preflight).
	m := localMedia{mime: "application/octet-stream", forceFile: true}
	if planned.Size <= o.splitLimit {
		var ok bool
		m, ok = prepared[planned.Path]
		if !ok {
			m, err = inspectLocalMedia(ctx, f, planned, o)
			if err != nil {
				return err
			}
		}
	}
	return forEachUploadPart(ctx, planned, o.splitLimit, f, func(part uploadPart, reader io.Reader) error {
		if err := checkLocalFile(f, planned); err != nil {
			return err
		}
		if err := sendLocalPart(ctx, rpc, dp, topic, planned, f, part, reader, o, m); err != nil {
			return err
		}
		if part.Number < part.Total {
			return waitLocal(ctx, o.delay)
		}
		return nil
	})
}

func sendLocalPart(ctx context.Context, rpc *tg.Client, dp tg.InputPeerClass, topic int, planned localFile, f *os.File, part uploadPart, reader io.Reader, o localOptions, m localMedia) error {
	name := part.Name
	mt := m.mime
	attrs := []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: name}}
	if m.video != nil {
		v := m.video
		attrs = append(attrs, &tg.DocumentAttributeVideo{Duration: v.Duration, W: v.Width, H: v.Height, SupportsStreaming: v.Streaming})
	}
	target := "chat"
	if topic > 0 {
		target = fmt.Sprintf("topic %d", topic)
	}
	fmt.Printf("Uploading %q (%d/%d, %d bytes) -> %s\n", name, part.Number, part.Total, part.Size, target)
	up := uploader.NewUploader(rpc).WithPartSize(512 * 1024).WithThreads(o.threads).WithProgress(&uploadProgress{enabled: !o.noProgress})
	input, err := up.Upload(ctx, uploader.NewUpload(name, reader, part.Size))
	if err != nil {
		return fmt.Errorf("transfer: %w", err)
	}
	if err := checkLocalFile(f, planned); err != nil {
		return fmt.Errorf("not sending: %w", err)
	}
	var media tg.InputMediaClass = &tg.InputMediaUploadedDocument{File: input, MimeType: mt, Attributes: attrs, ForceFile: m.forceFile, NosoundVideo: m.video != nil && (o.video || m.video.NoSound)}
	if o.photo && !m.forceFile && m.video == nil && (mt == "image/jpeg" || mt == "image/png") {
		media = &tg.InputMediaUploadedPhoto{File: input}
	}
	rid, err := freshRandomID()
	if err != nil {
		return err
	}
	req := &tg.MessagesSendMediaRequest{Peer: dp, Media: media, Message: o.caption, RandomID: rid, Silent: !o.notify}
	if topic > 1 {
		req.SetReplyTo(&tg.InputReplyToMessage{ReplyToMsgID: topic})
	}
	u, err := rpc.MessagesSendMedia(ctx, req)
	if err != nil {
		return fmt.Errorf("send media: %w", err)
	}
	if !uploadAcknowledged(u, rid) {
		return errors.New("send response lacks confirmation; verify destination")
	}
	fmt.Printf("Sent %q -> %s\n", name, target)
	return nil
}
func uploadAcknowledged(u tg.UpdatesClass, rid int64) bool {
	var us []tg.UpdateClass
	switch v := u.(type) {
	case *tg.Updates:
		us = v.Updates
	case *tg.UpdatesCombined:
		us = v.Updates
	case *tg.UpdateShort:
		us = []tg.UpdateClass{v.Update}
	case *tg.UpdateShortSentMessage:
		return v.ID > 0
	}
	for _, x := range us {
		if v, ok := x.(*tg.UpdateMessageID); ok && v.RandomID == rid && v.ID > 0 {
			return true
		}
	}
	return false
}
