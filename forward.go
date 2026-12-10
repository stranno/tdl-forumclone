package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gotd/td/tg"
	"github.com/iyear/tdl/extension"
)

type forwardOptions struct {
	sources, includes, excludes                                          pathFlags
	to, title, statePath, ext, order                                     string
	auto, newTopic, apply, all, keepAuthor, list, listAll, retry, accept bool
	topic, fromTopic, limit                                              int
	min, max                                                             int64
	delay                                                                time.Duration
	filter                                                               forwardFilter
}

func forwardCommand(args []string) error {
	var o forwardOptions
	f := flag.NewFlagSet("forward", flag.ContinueOnError)
	f.Var(&o.sources, "from", "source channel or supergroup ID (repeatable)")
	f.StringVar(&o.to, "to", "", "destination forum ID")
	f.StringVar(&o.title, "title", "", "create/reuse topic by exact title")
	f.BoolVar(&o.auto, "auto-title", false, "use the source channel or source topic title")
	f.IntVar(&o.fromTopic, "from-topic", 0, "source forum topic ID (1 = General; one source only)")
	f.StringVar(&o.order, "sort", "date", "publication order: date or natural filename order: name")
	f.IntVar(&o.topic, "topic", 0, "existing destination topic ID")
	f.BoolVar(&o.newTopic, "new", false, "create a separate topic on first run; resume it on later runs")
	f.BoolVar(&o.all, "all", false, "include ordinary text and other messages (incompatible with file filters)")
	f.StringVar(&o.ext, "filter", "", "comma-separated file extensions, e.g. mp4,mkv,pdf")
	f.Var(&o.includes, "match", "include filename glob (case-insensitive, repeatable; any match)")
	f.Var(&o.excludes, "exclude", "exclude filename glob (case-insensitive, repeatable; any match)")
	f.Int64Var(&o.min, "min-size", 0, "minimum document size in bytes")
	f.Int64Var(&o.max, "max-size", 0, "maximum document size in bytes (0 = unlimited)")
	f.BoolVar(&o.keepAuthor, "keep-author", false, "retain original attribution")
	f.BoolVar(&o.list, "list", false, "list selected messages and media metadata before forwarding")
	f.BoolVar(&o.listAll, "list-all", false, "preview and list the entire matching history, ignoring the checkpoint")
	f.BoolVar(&o.apply, "apply", false, "execute writes (default preview)")
	f.StringVar(&o.statePath, "state", "", "custom progress JSON (single source only)")
	f.BoolVar(&o.retry, "retry-pending", false, "retry ambiguous pending batch after manual verification")
	f.BoolVar(&o.accept, "accept-pending", false, "accept pending batch after verifying all messages arrived")
	f.IntVar(&o.limit, "batch", 50, "ordinary messages per request (1-100)")
	f.DurationVar(&o.delay, "delay", time.Second, "pause between write requests")
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: tdl forumclone forward --from CHAT [--from-topic ID] --to FORUM (--title TITLE | --auto-title | --topic ID) [flags]")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	count := 0
	if o.title != "" {
		count++
	}
	if o.auto {
		count++
	}
	if o.topic > 0 {
		count++
	}
	if f.NArg() != 0 || len(o.sources) == 0 || o.to == "" || count != 1 || o.topic < 0 || (o.newTopic && o.topic != 0) || o.limit < 1 || o.limit > 100 || o.delay < 0 || (o.retry && o.accept) || (!o.apply && (o.retry || o.accept)) || (len(o.sources) > 1 && (!o.auto || o.statePath != "" || o.retry || o.accept)) {
		f.Usage()
		return fmt.Errorf("invalid arguments; multiple sources require --auto-title and separate default state files")
	}
	if o.fromTopic < 0 || (o.fromTopic > 0 && len(o.sources) != 1) || (o.order != "date" && o.order != "name") {
		return fmt.Errorf("--from-topic requires one source and a positive ID; --sort must be date or name")
	}
	if o.listAll && o.apply {
		return fmt.Errorf("--list-all is preview-only; use --list --apply to forward new messages")
	}
	if o.title != "" {
		if err := validTitle(o.title); err != nil {
			return err
		}
	}
	var err error
	o.filter, err = parseForwardFilter(o.ext, o.min, o.max)
	if err != nil {
		return err
	}
	o.filter, err = o.filter.withPatterns(o.includes, o.excludes)
	if err != nil {
		return err
	}
	if o.all && o.filter != (forwardFilter{}) {
		return fmt.Errorf("--all cannot be combined with file filters")
	}
	dst, err := rawID(o.to)
	if err != nil {
		return err
	}
	var sources []int64
	seen := map[int64]bool{}
	for _, text := range o.sources {
		id, err := rawID(text)
		if err != nil {
			return err
		}
		if (id == dst && o.fromTopic == 0) || seen[id] {
			return fmt.Errorf("duplicate source or source equals destination: %d", id)
		}
		seen[id] = true
		sources = append(sources, id)
	}
	extension.New(extension.Options{})(func(ctx context.Context, e *extension.Extension) error {
		return runChannelForward(ctx, e, sources, dst, o)
	})
	return nil
}

type channelSource struct {
	peer      *tg.InputPeerChannel
	title     string
	protected bool
}

func runChannelForward(ctx context.Context, e *extension.Extension, sources []int64, dst int64, o forwardOptions) error {
	api := e.Client().API()
	self, err := e.Client().Self(ctx)
	if err != nil {
		return err
	}
	// Resolve every source and validate names before making any change.
	var inputs []channelSource
	names := map[string]bool{}
	var dp *tg.InputPeerChannel
	for _, src := range sources {
		sp, d, err := resolve(ctx, api, src, dst)
		if err != nil {
			return err
		}
		dp = d
		peers := []tg.InputChannelClass{&tg.InputChannel{ChannelID: src, AccessHash: sp.AccessHash}}
		if src != dst {
			peers = append(peers, &tg.InputChannel{ChannelID: dst, AccessHash: dp.AccessHash})
		}
		r, err := api.ChannelsGetChannels(ctx, peers)
		if err != nil {
			return err
		}
		var source, dest *tg.Channel
		for _, raw := range r.GetChats() {
			if c, ok := raw.(*tg.Channel); ok {
				if c.ID == src {
					source = c
				}
				if c.ID == dst {
					dest = c
				}
			}
		}
		if source == nil || (!source.Broadcast && !source.Megagroup) {
			return fmt.Errorf("source %d must be an accessible channel or supergroup", src)
		}
		if source.Forum != (o.fromTopic > 0) {
			return fmt.Errorf("source %d: forum sources require --from-topic; ordinary channels/groups do not accept it", src)
		}
		if dest == nil || !dest.Forum || !dest.Megagroup {
			return fmt.Errorf("destination %d is not an accessible supergroup forum", dst)
		}
		if source.Noforwards && o.apply {
			return fmt.Errorf("source %d has protected content; forwarding is not permitted", src)
		}
		sourceTitle := source.Title
		if o.fromTopic > 0 {
			known, err := topics(ctx, api, sp)
			if err != nil {
				return fmt.Errorf("source topics: %w", err)
			}
			t, ok := known[o.fromTopic]
			if !ok {
				return fmt.Errorf("source topic %d not found", o.fromTopic)
			}
			sourceTitle = t.Title
		}
		if o.auto {
			if err := validTitle(sourceTitle); err != nil {
				return err
			}
			if names[sourceTitle] {
				return fmt.Errorf("multiple sources share title %q; run separately using distinct --title values", sourceTitle)
			}
			names[sourceTitle] = true
		}
		inputs = append(inputs, channelSource{sp, sourceTitle, source.Noforwards})
	}
	if o.apply {
		lock := filepath.Join(e.Config().DataDir, fmt.Sprintf("local-%d-%d.lock", self.ID, dst))
		if err = os.MkdirAll(filepath.Dir(lock), 0700); err != nil {
			return err
		}
		if err = os.Mkdir(lock, 0700); err != nil {
			return fmt.Errorf("cannot acquire %s: %w", lock, err)
		}
		defer os.Remove(lock)
	}
	usedTargets := map[int]int64{}
	for _, input := range inputs {
		if err = forwardOneChannel(ctx, api, e.Config().DataDir, self.ID, input, dp, o, usedTargets); err != nil {
			return fmt.Errorf("source %d: %w", input.peer.ChannelID, err)
		}
	}
	return nil
}

func messageMedia(m *tg.Message) (string, int64, string, bool) {
	switch v := m.Media.(type) {
	case *tg.MessageMediaPhoto:
		return fmt.Sprintf("photo_%d.jpg", m.ID), -1, "photo", true
	case *tg.MessageMediaDocument:
		if doc, ok := v.Document.(*tg.Document); ok {
			name := ""
			for _, raw := range doc.Attributes {
				if a, ok := raw.(*tg.DocumentAttributeFilename); ok {
					name = a.FileName
					break
				}
			}
			if name == "" {
				name = fmt.Sprintf("document_%d", m.ID)
			}
			return name, int64(doc.Size), doc.MimeType, true
		}
		return fmt.Sprintf("document_%d", m.ID), -1, "document", true
	default:
		return "", -1, "message", false
	}
}
func scanChannel(ctx context.Context, api *tg.Client, sp *tg.InputPeerChannel, last, window int, done map[int]bool, o forwardOptions) ([]mediaRow, error) {
	var rows []mediaRow
	offset := 0
	pages := 0
	seen := map[int]bool{}
	for {
		var res tg.MessagesMessagesClass
		var err error
		if o.fromTopic > 1 {
			res, err = api.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{Peer: sp, MsgID: o.fromTopic, OffsetID: offset, Limit: 100})
		} else {
			res, err = api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: sp, OffsetID: offset, Limit: 100})
		}
		if err != nil {
			return nil, err
		}
		mod, ok := res.AsModified()
		if !ok {
			return nil, fmt.Errorf("unexpected history response")
		}
		msgs := mod.GetMessages()
		if len(msgs) == 0 {
			break
		}
		min := 0
		for _, raw := range msgs {
			var id int
			switch m := raw.(type) {
			case *tg.Message:
				id = m.ID
			case *tg.MessageService:
				id = m.ID
			case *tg.MessageEmpty:
				id = m.ID
			default:
				return nil, fmt.Errorf("unknown history type %T", raw)
			}
			if id > 0 && (min == 0 || id < min) {
				min = id
			}
			if id <= last || seen[id] || done[id] || (window > 0 && id > window) {
				continue
			}
			seen[id] = true
			m, ok := raw.(*tg.Message)
			if !ok {
				continue
			}
			if o.fromTopic == 1 {
				// General is not an ordinary reply thread. Exclude all other forum topics.
				if h, ok := m.ReplyTo.(*tg.MessageReplyHeader); ok && h.ForumTopic {
					t := h.ReplyToTopID
					if t == 0 {
						t = h.ReplyToMsgID
					}
					if t == 0 {
						return nil, fmt.Errorf("unknown topic for message %d", id)
					}
					if t != 1 {
						continue
					}
				}
			}
			name, size, kind, media := messageMedia(m)
			if !o.all && (!media || !o.filter.matches(name, size)) {
				continue
			}
			if m.Noforwards && o.apply {
				return nil, fmt.Errorf("protected message %d; forwarding not permitted", id)
			}
			rows = append(rows, mediaRow{item{id, 1, m.GroupedID}, name, size, kind})
		}
		pages++
		if pages%20 == 0 {
			fmt.Printf("Scanned %d pages, %d selected messages\n", pages, len(rows))
		}
		if min == 0 || (offset != 0 && min >= offset) {
			return nil, fmt.Errorf("history pagination made no progress")
		}
		if min <= last {
			break
		}
		offset = min
	}
	return rows, nil
}
func forwardOneChannel(ctx context.Context, api *tg.Client, dataDir string, account int64, input channelSource, dp *tg.InputPeerChannel, o forwardOptions, usedTargets map[int]int64) error {
	src, dst := input.peer.ChannelID, dp.ChannelID
	selector := "auto"
	title := input.title
	if o.title != "" {
		selector = "title:" + o.title
		title = o.title
	}
	if o.topic != 0 {
		selector = fmt.Sprintf("id:%d", o.topic)
	}
	scope := forwardScope{Account: account, Source: src, Destination: dst, Selector: selector, New: o.newTopic, All: o.all, KeepAuthor: o.keepAuthor, Filter: o.filter, FromTopic: o.fromTopic}
	path := o.statePath
	if path == "" {
		path = filepath.Join(dataDir, forwardStateName(scope))
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	fmt.Printf("Source: %q (chat %d, topic %d) -> forum %d; sort %s\nState: %s\n", input.title, src, o.fromTopic, dst, o.order, path)
	if input.protected {
		fmt.Println("Protected source: preview only; forwarding is not permitted.")
	}
	if o.apply {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		lock := path + ".lock"
		if err = os.Mkdir(lock, 0700); err != nil {
			return fmt.Errorf("cannot acquire %s: %w", lock, err)
		}
		defer os.Remove(lock)
	}
	s := channelState{Scope: scope}
	data, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(data, &s); err != nil {
			return err
		}
		if err = s.check(scope); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if !o.listAll {
		if err := s.checkOrder(o.order); err != nil {
			return err
		}
	}
	if s.Creating {
		return fmt.Errorf("unresolved topic creation: inspect destination and recover state as described in README")
	}
	if s.Pending != nil && !o.retry && !o.accept && o.apply {
		return fmt.Errorf("pending batch %v; verify destination and use --retry-pending or --accept-pending", s.Pending.IDs)
	}
	if (o.retry || o.accept) && s.Pending == nil {
		return fmt.Errorf("no pending batch to recover")
	}
	known, err := topics(ctx, api, dp)
	if err != nil {
		return err
	}
	target := s.Target
	if target == 0 {
		target = o.topic
		if target == 0 && !o.newTopic {
			choices := make([]topicChoice, 0, len(known))
			for _, t := range known {
				choices = append(choices, topicChoice{t.ID, t.Title, t.Closed})
			}
			choice, err := selectTopic(title, choices)
			if err != nil {
				return err
			}
			target = choice.ID
		}
	}
	if target > 0 {
		if src == dst && target == o.fromTopic {
			return fmt.Errorf("source and destination topics must be different; use --new or another title/ID")
		}
		if previous, ok := usedTargets[target]; ok && previous != src {
			return fmt.Errorf("sources %d and %d map to the same destination topic %d; run separately and check mapping", previous, src, target)
		}
		usedTargets[target] = src
		t, ok := known[target]
		if !ok {
			return fmt.Errorf("destination topic %d is missing", target)
		}
		if t.Closed && o.apply {
			return fmt.Errorf("destination topic %d is closed", target)
		}
		fmt.Printf("Destination topic %d %q\n", target, t.Title)
	} else {
		fmt.Printf("Destination topic NEW %q\n", title)
	}
	last, window, done := s.Last, s.Window, s.Done
	if o.listAll {
		last, window, done = 0, 0, nil
	}
	rows, err := scanChannel(ctx, api, input.peer, last, window, done, o)
	if err != nil {
		return err
	}
	work, ordered, err := planForward(rows, o.order, o.limit)
	if err != nil {
		return err
	}
	if o.list || o.listAll {
		fmt.Println("Message ID\tBytes\tType\tFilename")
	}
	var bytes int64
	unknown := 0
	for _, r := range ordered {
		if r.size >= 0 {
			bytes += r.size
		} else if r.name != "" {
			unknown++
		}
		if o.list || o.listAll {
			fmt.Printf("%d\t%d\t%s\t%q\n", r.item.ID, r.size, r.kind, r.name)
		}
	}
	fmt.Printf("Selected %d messages in %d batches; %.2f MiB known size, %d media with unknown size\n", len(ordered), len(work), float64(bytes)/1048576, unknown)
	if !o.apply {
		fmt.Println("Preview only. Use --apply to execute.")
		return nil
	}
	if s.Seed == 0 {
		s.Seed, err = freshRandomID()
		if err != nil {
			return err
		}
	}
	if target == 0 {
		s.Creating = true
		if err = save(path, &s); err != nil {
			return err
		}
		u, err := api.MessagesCreateForumTopic(ctx, &tg.MessagesCreateForumTopicRequest{Peer: dp, Title: title, RandomID: s.Seed})
		if err != nil {
			return fmt.Errorf("create %q: %w", title, err)
		}
		target = createdID(u, s.Seed)
		if target <= 1 {
			return fmt.Errorf("could not confirm created topic; inspect destination before continuing")
		}
		s.Creating = false
		usedTargets[target] = src
		s.Target = target
		if err = save(path, &s); err != nil {
			return err
		}
		fmt.Printf("Created topic %d %q\n", target, title)
		if err = waitLocal(ctx, o.delay); err != nil {
			return err
		}
	} else {
		s.Target = target
		if err = save(path, &s); err != nil {
			return err
		}
	}
	if o.order == "name" && s.Window == 0 && len(rows) > 0 {
		for _, r := range rows {
			if r.item.ID > s.Window {
				s.Window = r.item.ID
			}
		}
		if err = save(path, &s); err != nil {
			return err
		}
	}
	send := func(b batch) error {
		ids := make([]int64, len(b.IDs))
		for i, id := range b.IDs {
			ids[i] = s.messageRandomID(id)
		}
		return sendForwardBatch(ctx, api, input.peer, dp, s.Target, b.IDs, ids, o.keepAuthor)
	}
	commit := func(b batch) error { s.commitBatch(b); return save(path, &s) }
	if s.Pending != nil {
		b := *s.Pending
		if o.retry {
			if err = send(b); err != nil {
				return err
			}
			if err = waitLocal(ctx, o.delay); err != nil {
				return err
			}
		}
		if err = commit(b); err != nil {
			return err
		}
	}
	for _, b := range work {
		ids := b.IDs[:0]
		for _, id := range b.IDs {
			if !s.completed(id) {
				ids = append(ids, id)
			}
		}
		b.IDs = ids
		if len(ids) == 0 {
			continue
		}
		s.Pending = &b
		if err = save(path, &s); err != nil {
			return err
		}
		if err = send(b); err != nil {
			return fmt.Errorf("forward %v: %w", b.IDs, err)
		}
		if err = commit(b); err != nil {
			return err
		}
		fmt.Printf("Forwarded %d messages -> topic %d\n", len(ids), s.Target)
		if err = waitLocal(ctx, o.delay); err != nil {
			return err
		}
	}
	if s.Window > 0 {
		s.finishWindow()
		if err = save(path, &s); err != nil {
			return err
		}
	}
	fmt.Println("Done. Repeat the same command to copy new messages.")
	return nil
}
