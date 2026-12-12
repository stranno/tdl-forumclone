package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/iyear/tdl/extension"
)

type state struct {
	Account     int64       `json:"account"`
	Source      int64       `json:"source"`
	Destination int64       `json:"destination"`
	All         bool        `json:"all"`
	KeepAuthor  bool        `json:"keep_author"`
	Topics      map[int]int `json:"topics"`
	Last        int         `json:"last_message"`
	Creating    int         `json:"creating_topic,omitempty"`
	Pending     *batch      `json:"pending_batch,omitempty"`
}

var from, to, statePath string
var apply, all, keepAuthor, topicsOnly, retryPending, acceptPending bool
var noSyncIcons, noSyncNames bool
var delay time.Duration
var batchSize int

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "create", "upload":
			if err := localCommand(os.Args[1], os.Args[2:]); err != nil {
				die(err)
			}
			return
		case "forward":
			if err := forwardCommand(os.Args[2:]); err != nil {
				die(err)
			}
			return
		case "version", "--version":
			fmt.Println("tdl-forumclone v0.3.5")
			return
		}
	}
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "tdl-forumclone v0.3.5\nUsage: tdl forumclone [clone flags] | create [flags] | upload [flags] | forward [flags]\nUse create --help, upload --help or forward --help for subcommands.\nClone flags:")
		flag.PrintDefaults()
	}
	flag.StringVar(&from, "from", "", "source forum numeric ID")
	flag.StringVar(&to, "to", "", "destination forum numeric ID")
	flag.StringVar(&statePath, "state", "", "progress file (default: extension data directory)")
	flag.BoolVar(&apply, "apply", false, "actually create topics and forward (default: preview)")
	flag.BoolVar(&all, "all", false, "copy ordinary text messages as well as media")
	flag.BoolVar(&keepAuthor, "keep-author", false, "retain original forwarding attribution")
	flag.BoolVar(&topicsOnly, "topics-only", false, "create or update topic names and icons without forwarding messages")
	flag.BoolVar(&noSyncNames, "no-sync-names", false, "leave existing destination topic names unchanged")
	flag.BoolVar(&noSyncIcons, "no-sync-icons", false, "leave existing destination topic icons unchanged")
	flag.BoolVar(&retryPending, "retry-pending", false, "retry ambiguous pending forward after checking destination")
	flag.BoolVar(&acceptPending, "accept-pending", false, "mark pending batch as delivered after manual verification")
	flag.DurationVar(&delay, "delay", time.Second, "minimum pause between write requests")
	flag.IntVar(&batchSize, "batch", 50, "maximum ordinary messages per request (1-100)")
	flag.Parse()
	if flag.NArg() != 0 || from == "" || to == "" || delay < 0 || batchSize < 1 || batchSize > 100 || (retryPending && acceptPending) || (!apply && (retryPending || acceptPending)) {
		flag.Usage()
		os.Exit(2)
	}
	src, err := rawID(from)
	if err != nil {
		die(err)
	}
	dst, err := rawID(to)
	if err != nil {
		die(err)
	}
	if src == dst {
		die(fmt.Errorf("source and destination must differ"))
	}
	extension.New(extension.Options{})(func(ctx context.Context, e *extension.Extension) error { return run(ctx, e, src, dst) })
}
func die(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
func pause(ctx context.Context) error {
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func resolve(ctx context.Context, api *tg.Client, src, dst int64) (*tg.InputPeerChannel, *tg.InputPeerChannel, error) {
	found := map[int64]*tg.InputPeerChannel{}
	for _, folder := range []int{0, 1} {
		it := dialogs.NewQueryBuilder(api).GetDialogs().FolderID(folder).BatchSize(100).Iter()
		for it.Next(ctx) {
			if p, ok := it.Value().Peer.(*tg.InputPeerChannel); ok && (p.ChannelID == src || p.ChannelID == dst) {
				found[p.ChannelID] = p
			}
			if len(found) == 2 || (src == dst && found[src] != nil) {
				return found[src], found[dst], nil
			}
		}
		if err := it.Err(); err != nil {
			return nil, nil, err
		}
	}
	return nil, nil, fmt.Errorf("both groups must be accessible in this account's dialog list; missing source=%t destination=%t", found[src] == nil, found[dst] == nil)
}

// Verify actual group types and names before any write.
func validateGroups(ctx context.Context, api *tg.Client, sp, dp *tg.InputPeerChannel) error {
	r, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: sp.ChannelID, AccessHash: sp.AccessHash}, &tg.InputChannel{ChannelID: dp.ChannelID, AccessHash: dp.AccessHash}})
	if err != nil {
		return err
	}
	found := map[int64]*tg.Channel{}
	for _, raw := range r.GetChats() {
		if c, ok := raw.(*tg.Channel); ok {
			found[c.ID] = c
		}
	}
	for _, p := range []*tg.InputPeerChannel{sp, dp} {
		c := found[p.ChannelID]
		if c == nil || !c.Forum || !c.Megagroup {
			return fmt.Errorf("group %d is not an accessible supergroup forum", p.ChannelID)
		}
	}
	fmt.Printf("Source: %q (%d)\nDestination: %q (%d)\n", found[sp.ChannelID].Title, sp.ChannelID, found[dp.ChannelID].Title, dp.ChannelID)
	if !topicsOnly && found[sp.ChannelID].Noforwards {
		return fmt.Errorf("source has protected content; forwarding is not permitted")
	}
	return nil
}

func topics(ctx context.Context, api *tg.Client, p *tg.InputPeerChannel) (map[int]*tg.ForumTopic, error) {
	result := map[int]*tg.ForumTopic{}
	req := &tg.MessagesGetForumTopicsRequest{Peer: p, Limit: 100}
	for {
		page, err := api.MessagesGetForumTopics(ctx, req)
		if err != nil {
			return nil, err
		}
		if len(page.Topics) == 0 {
			if len(result) < page.Count {
				return nil, fmt.Errorf("topic list ended early (%d/%d)", len(result), page.Count)
			}
			return result, nil
		}
		var last *tg.ForumTopic
		before := len(result)
		for _, x := range page.Topics {
			if t, ok := x.(*tg.ForumTopic); ok {
				result[t.ID] = t
				last = t
			}
		}
		if len(result) >= page.Count {
			return result, nil
		}
		if last == nil || len(result) == before {
			return nil, fmt.Errorf("topic pagination stopped early (%d/%d)", len(result), page.Count)
		}
		date := last.Date
		if !page.OrderByCreateDate {
			found := false
			for _, m := range page.Messages {
				switch v := m.(type) {
				case *tg.Message:
					if v.ID == last.TopMessage {
						date = v.Date
						found = true
					}
				case *tg.MessageService:
					if v.ID == last.TopMessage {
						date = v.Date
						found = true
					}
				}
			}
			if !found {
				return nil, fmt.Errorf("missing pagination date for topic %d", last.ID)
			}
		}
		req.OffsetDate = date
		req.OffsetID = last.TopMessage
		req.OffsetTopic = last.ID
	}
}
func history(ctx context.Context, api *tg.Client, p *tg.InputPeerChannel, known map[int]*tg.ForumTopic, last int) ([]item, error) {
	var out []item
	seen := map[int]bool{}
	offset := 0
	pages := 0
	for {
		res, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: p, OffsetID: offset, Limit: 100})
		if err != nil {
			return nil, err
		}
		modified, ok := res.AsModified()
		if !ok {
			return nil, fmt.Errorf("unexpected history response")
		}
		msgs := modified.GetMessages()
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
				return nil, fmt.Errorf("unknown history message type %T", raw)
			}
			if id > 0 && (min == 0 || id < min) {
				min = id
			}
			if id <= last || seen[id] {
				continue
			}
			seen[id] = true
			m, ok := raw.(*tg.Message)
			if !ok {
				continue
			}
			if !all {
				switch m.Media.(type) {
				case *tg.MessageMediaPhoto, *tg.MessageMediaDocument:
				default:
					continue
				}
			}
			if m.Noforwards {
				return nil, fmt.Errorf("protected message %d: forwarding not permitted", id)
			}
			topic := 1
			if h, ok := m.ReplyTo.(*tg.MessageReplyHeader); ok && h.ForumTopic {
				topic = h.ReplyToTopID
				if topic == 0 {
					topic = h.ReplyToMsgID
				}
				if topic <= 1 {
					return nil, fmt.Errorf("cannot determine topic for message %d", id)
				}
			}
			if _, ok := known[topic]; !ok && topic != 1 {
				return nil, fmt.Errorf("message %d references unknown topic %d; stopping rather than misrouting", id, topic)
			}
			out = append(out, item{id, topic, m.GroupedID})
		}
		pages++
		if pages%20 == 0 {
			fmt.Printf("Scanned %d pages, %d selected messages\n", pages, len(out))
		}
		if min == 0 || (offset != 0 && min >= offset) {
			return nil, fmt.Errorf("history pagination made no progress")
		}
		if min <= last {
			break
		}
		offset = min
	}
	return out, nil
}
func readState(path string, account, src, dst int64) (*state, error) {
	s := &state{Account: account, Source: src, Destination: dst, All: all, KeepAuthor: keepAuthor, Topics: map[int]int{1: 1}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Account != account || s.Source != src || s.Destination != dst || s.All != all || s.KeepAuthor != keepAuthor || s.Topics == nil || s.Topics[1] != 1 {
		return nil, fmt.Errorf("state does not match account/groups/options: %s", path)
	}
	return s, nil
}
func save(path string, s any) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".forumclone-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func createdID(u tg.UpdatesClass, rid int64) int {
	var us []tg.UpdateClass
	switch v := u.(type) {
	case *tg.Updates:
		us = v.Updates
	case *tg.UpdatesCombined:
		us = v.Updates
	case *tg.UpdateShort:
		us = []tg.UpdateClass{v.Update}
	}
	for _, x := range us {
		if v, ok := x.(*tg.UpdateMessageID); ok && v.RandomID == rid {
			return v.ID
		}
	}
	for _, x := range us {
		if v, ok := x.(*tg.UpdateNewChannelMessage); ok {
			if m, ok := v.Message.(*tg.MessageService); ok {
				if _, ok := m.Action.(*tg.MessageActionTopicCreate); ok {
					return m.ID
				}
			}
		}
	}
	return 0
}
func forward(ctx context.Context, api *tg.Client, sp, dp *tg.InputPeerChannel, s *state, b batch) error {
	ids := make([]int64, len(b.IDs))
	for i, id := range b.IDs {
		ids[i] = randomID(s.Account, s.Source, s.Destination, "forward", id)
	}
	return sendForwardBatch(ctx, api, sp, dp, s.Topics[b.Topic], b.IDs, ids, keepAuthor)
}

// Acknowledge every message before advancing a persistent checkpoint.
func sendForwardBatch(ctx context.Context, api *tg.Client, sp, dp *tg.InputPeerChannel, target int, messages []int, ids []int64, retainAuthor bool) error {
	if target <= 0 {
		return fmt.Errorf("invalid destination topic %d", target)
	}
	req := &tg.MessagesForwardMessagesRequest{FromPeer: sp, ToPeer: dp, ID: messages, RandomID: ids, Silent: true, DropAuthor: !retainAuthor}
	if target != 1 {
		req.SetTopMsgID(target)
	}
	u, err := api.MessagesForwardMessages(ctx, req)
	if err != nil {
		return err
	}
	// Require positive acknowledgement for every requested random ID.
	var us []tg.UpdateClass
	switch v := u.(type) {
	case *tg.Updates:
		us = v.Updates
	case *tg.UpdatesCombined:
		us = v.Updates
	case *tg.UpdateShort:
		us = []tg.UpdateClass{v.Update}
	}
	ack := map[int64]bool{}
	for _, x := range us {
		if v, ok := x.(*tg.UpdateMessageID); ok {
			ack[v.RandomID] = v.ID > 0
		}
	}
	for _, id := range ids {
		if !ack[id] {
			return fmt.Errorf("forward response lacks a complete ID mapping; verify destination before resuming")
		}
	}
	return nil
}
func run(ctx context.Context, e *extension.Extension, src, dst int64) error {
	api := e.Client().API()
	self, err := e.Client().Self(ctx)
	if err != nil {
		return err
	}
	sp, dp, err := resolve(ctx, api, src, dst)
	if err != nil {
		return err
	}
	if err = validateGroups(ctx, api, sp, dp); err != nil {
		return err
	}
	if apply {
		guard, err := acquireLock(filepath.Join(e.Config().DataDir, fmt.Sprintf("local-%d-%d.lock", self.ID, dst)))
		if err != nil {
			return err
		}
		defer guard.Close()
	}
	a, err := topics(ctx, api, sp)
	if err != nil {
		return fmt.Errorf("source forum: %w", err)
	}
	d, err := topics(ctx, api, dp)
	if err != nil {
		return fmt.Errorf("destination forum: %w", err)
	}
	if statePath == "" {
		statePath = filepath.Join(e.Config().DataDir, fmt.Sprintf("forumclone-%d-%d-%d.json", self.ID, src, dst))
	}
	statePath, err = filepath.Abs(statePath)
	if err != nil {
		return err
	}
	fmt.Println("State:", statePath)
	if apply {
		if err = os.MkdirAll(filepath.Dir(statePath), 0700); err != nil {
			return err
		}
		lock := statePath + ".lock"
		guard, err := acquireLock(lock)
		if err != nil {
			return err
		}
		defer guard.Close()
	}
	s, err := readState(statePath, self.ID, src, dst)
	if err != nil {
		return err
	}
	if s.Creating != 0 {
		return fmt.Errorf("unresolved creation of source topic %d: inspect destination and recover state as described in README", s.Creating)
	}
	if s.Pending != nil && !retryPending && !acceptPending {
		return fmt.Errorf("unresolved forward batch %v: verify destination; use --accept-pending or --retry-pending", s.Pending.IDs)
	}
	targets := map[int]int{}
	for k, v := range s.Topics {
		if v <= 0 {
			return fmt.Errorf("invalid mapping %d -> %d", k, v)
		}
		if old, ok := targets[v]; ok && old != k {
			return fmt.Errorf("duplicate destination mapping %d", v)
		}
		targets[v] = k
		if v != 1 {
			if _, ok := d[v]; !ok {
				return fmt.Errorf("mapped destination topic %d is missing", v)
			}
		}
	}
	order := make([]int, 0, len(a))
	for id := range a {
		order = append(order, id)
	}
	sort.Ints(order)
	fmt.Printf("Source %d -> destination %d; %d source topics; apply=%t\n", src, dst, len(a), apply)
	type topicUpdate struct {
		source, target           int
		title                    string
		emoji                    int64
		nameChanged, iconChanged bool
	}
	var topicUpdates []topicUpdate
	for _, id := range order {
		t := a[id]
		if mapped, ok := s.Topics[id]; ok {
			fmt.Printf("  %d -> %d %q\n", id, mapped, t.Title)
			if target := d[mapped]; target != nil {
				edit, warn := topicIconChanges(!noSyncIcons, id, mapped, t.IconEmojiID, target.IconEmojiID, t.IconColor, target.IconColor)
				rename := topicNameChanges(!noSyncNames, id, mapped, t.Title, target.Title)
				if rename || edit {
					topicUpdates = append(topicUpdates, topicUpdate{id, mapped, t.Title, t.IconEmojiID, rename, edit})
				}
				if rename {
					fmt.Printf("    Name change: %q -> %q\n", target.Title, t.Title)
				}
				if edit {
					fmt.Printf("    Icon change: %d -> %d\n", target.IconEmojiID, t.IconEmojiID)
				}
				if warn {
					fmt.Printf("    Warning: fallback color differs for topic %d -> %d; Telegram cannot edit fallback color\n", id, mapped)
				}
			}
		} else {
			fmt.Printf("  %d -> NEW %q\n", id, t.Title)
		}
	}
	fmt.Printf("Existing topic metadata updates: %d\n", len(topicUpdates))
	if !apply {
		fmt.Println("Preview only. No Telegram writes.")
		if topicsOnly {
			return nil
		}
	}
	// Preview scans history too, so counts can be checked before writes.
	var items []item
	var work []batch
	if !topicsOnly {
		items, err = history(ctx, api, sp, a, s.Last)
		if err != nil {
			return err
		}
		work, err = batches(items, batchSize)
		if err != nil {
			return err
		}
		fmt.Printf("Selected %d messages in %d batches\n", len(items), len(work))
	}
	if !apply {
		return nil
	}
	if s.Pending != nil && topicsOnly {
		return fmt.Errorf("resolve pending batch before topics-only operation")
	}
	// Existing topics are addressed by their persisted IDs, never by title.
	// No message checkpoint changes are needed for metadata edits.
	for _, change := range topicUpdates {
		if err = ctx.Err(); err != nil {
			return err
		}
		req := &tg.MessagesEditForumTopicRequest{Peer: dp, TopicID: change.target}
		if change.nameChanged {
			req.SetTitle(change.title)
		}
		if change.iconChanged {
			// Include the flag even when emoji ID is zero.
			req.SetIconEmojiID(change.emoji)
		}
		if _, err = api.MessagesEditForumTopic(ctx, req); err != nil && !tgerr.Is(err, "TOPIC_NOT_MODIFIED") {
			return fmt.Errorf("sync metadata of topic %d -> %d: %w (use --no-sync-names and/or --no-sync-icons to leave existing metadata unchanged)", change.source, change.target, err)
		}
		fmt.Printf("Synced topic %d -> %d (name=%t, icon=%t)\n", change.source, change.target, change.nameChanged, change.iconChanged)
		if err = pause(ctx); err != nil {
			return err
		}
	}
	// Never implicitly merge topics based on titles, even if they match.
	for _, id := range order {
		if _, ok := s.Topics[id]; ok {
			continue
		}
		t := a[id]
		s.Creating = id
		if err = save(statePath, s); err != nil {
			return err
		}
		rid := randomID(s.Account, src, dst, "topic", id)
		req := &tg.MessagesCreateForumTopicRequest{Peer: dp, Title: t.Title, RandomID: rid, IconColor: t.IconColor, IconEmojiID: t.IconEmojiID}
		u, err := api.MessagesCreateForumTopic(ctx, req)
		if err != nil {
			return fmt.Errorf("create topic %d %q: %w", id, t.Title, err)
		}
		newID := createdID(u, rid)
		if newID <= 1 {
			return fmt.Errorf("could not confirm new topic ID; inspect destination before continuing")
		}
		s.Topics[id] = newID
		s.Creating = 0
		if err = save(statePath, s); err != nil {
			return err
		}
		fmt.Printf("Created %d -> %d %q\n", id, newID, t.Title)
		if err = pause(ctx); err != nil {
			return err
		}
	}
	if topicsOnly {
		fmt.Println("Topic creation and metadata synchronization complete.")
		return nil
	}
	if s.Pending != nil {
		b := *s.Pending
		if retryPending {
			if err = forward(ctx, api, sp, dp, s, b); err != nil {
				return err
			}
		}
		s.Last = b.IDs[len(b.IDs)-1]
		s.Pending = nil
		if err = save(statePath, s); err != nil {
			return err
		}
	}
	for _, b := range work {
		// Pending recovery may have advanced the watermark after the scan.
		filtered := b.IDs[:0]
		for _, id := range b.IDs {
			if id > s.Last {
				filtered = append(filtered, id)
			}
		}
		b.IDs = filtered
		if len(b.IDs) == 0 {
			continue
		}
		if _, ok := s.Topics[b.Topic]; !ok {
			return fmt.Errorf("no destination mapping for topic %d", b.Topic)
		}
		if target := d[s.Topics[b.Topic]]; target != nil && target.Closed {
			return fmt.Errorf("destination topic %d is closed", target.ID)
		}
		s.Pending = &b
		if err = save(statePath, s); err != nil {
			return err
		}
		if err = forward(ctx, api, sp, dp, s, b); err != nil {
			return fmt.Errorf("forward %v: %w", b.IDs, err)
		}
		s.Last = b.IDs[len(b.IDs)-1]
		s.Pending = nil
		if err = save(statePath, s); err != nil {
			return err
		}
		fmt.Printf("Forwarded %d messages to topic %d; checkpoint %d\n", len(b.IDs), s.Topics[b.Topic], s.Last)
		if err = pause(ctx); err != nil {
			return err
		}
	}
	fmt.Println("Done. Run again to copy newer messages.")
	return nil
}
