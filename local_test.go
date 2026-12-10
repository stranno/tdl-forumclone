package main

import (
	"github.com/gotd/td/tg"
	"testing"
)

func TestUploadAcknowledgement(t *testing.T) {
	const rid int64 = 123
	good := &tg.UpdateMessageID{RandomID: rid, ID: 42}
	if !uploadAcknowledged(&tg.Updates{Updates: []tg.UpdateClass{good}}, rid) {
		t.Fatal("valid mapping rejected")
	}
	if uploadAcknowledged(&tg.Updates{Updates: []tg.UpdateClass{good}}, rid+1) {
		t.Fatal("wrong random ID accepted")
	}
	if uploadAcknowledged(&tg.Updates{}, rid) {
		t.Fatal("missing acknowledgement accepted")
	}
	if !uploadAcknowledged(&tg.UpdateShortSentMessage{ID: 42}, rid) {
		t.Fatal("short acknowledgement rejected")
	}
}
