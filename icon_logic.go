package main

// Topic 1 (General) and topics without a confirmed mapping are never edited.
// A zero emoji ID explicitly restores the fallback icon. Its color, unlike
// the emoji ID, is not editable through Telegram's editForumTopic method.
func topicIconChanges(enabled bool, sourceID, targetID int, sourceEmoji, targetEmoji int64, sourceColor, targetColor int) (editEmoji, colorMismatch bool) {
	if !enabled || sourceID <= 1 || targetID <= 1 {
		return false, false
	}
	return sourceEmoji != targetEmoji, sourceEmoji == 0 && sourceColor != targetColor
}

// General can be renamed, but its icon cannot be edited. Only confirmed
// mappings are used, and empty titles are never sent.
func topicNameChanges(enabled bool, sourceID, targetID int, sourceTitle, targetTitle string) bool {
	return enabled && sourceID > 0 && targetID > 0 && (sourceID == 1) == (targetID == 1) && sourceTitle != "" && sourceTitle != targetTitle
}
