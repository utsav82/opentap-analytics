package main

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/nats-io/nats.go"
)

type fakePublisher struct {
	subject string
	data    []byte
	err     error
}

func (f *fakePublisher) Publish(subject string, data []byte) error {
	f.subject, f.data = subject, data
	return f.err
}

func TestSendToDLQReportsPublishFailure(t *testing.T) {
	failure := errors.New("stream full")
	publisher := &fakePublisher{err: failure}
	msg := &nats.Msg{Subject: "events.ingest.project", Data: []byte(`{"bad":true}`)}
	if err := sendToDLQ(publisher, msg, "validation_error", "missing user"); !errors.Is(err, failure) {
		t.Fatalf("publish failure was hidden: %v", err)
	}
	if publisher.subject != "events.dlq" {
		t.Fatalf("published to %q, want events.dlq", publisher.subject)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(publisher.data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["original_subject"] != msg.Subject || payload["original_data"] != string(msg.Data) || payload["error_code"] != "validation_error" {
		t.Fatalf("dead-letter payload lost original message: %+v", payload)
	}
}
