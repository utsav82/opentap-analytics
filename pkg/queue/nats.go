package queue

import (
	"errors"
	"fmt"

	"github.com/nats-io/nats.go"
)

type NATSClient struct {
	Conn      *nats.Conn
	JetStream nats.JetStreamContext
}

func NewNATSClient(url, streamName string, maxBytes int64) (*NATSClient, error) {
	nc, err := nats.Connect(url)
	if err != nil {
		return nil, err
	}
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, err
	}
	if err := ensureStream(js, streamName, maxBytes); err != nil {
		nc.Close()
		return nil, err
	}
	return &NATSClient{Conn: nc, JetStream: js}, nil
}

type streamManager interface {
	StreamInfo(stream string, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	UpdateStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error)
}

func ensureStream(js streamManager, streamName string, maxBytes int64) error {
	info, err := js.StreamInfo(streamName)
	if errors.Is(err, nats.ErrStreamNotFound) {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:      streamName,
			Subjects:  []string{"events.ingest.>", "events.dlq"},
			Storage:   nats.FileStorage,
			MaxBytes:  maxBytes,
			Retention: nats.WorkQueuePolicy,
			Discard:   nats.DiscardNew,
		})
		if err == nil {
			return nil
		}
		// The API and worker may both create the stream during startup.
		if !errors.Is(err, nats.ErrStreamNameAlreadyInUse) {
			return fmt.Errorf("create NATS stream: %w", err)
		}
		info, err = js.StreamInfo(streamName)
	}
	if err != nil {
		return fmt.Errorf("inspect NATS stream: %w", err)
	}
	if info.Config.Discard == nats.DiscardNew && info.Config.MaxBytes == maxBytes {
		return nil
	}
	config := info.Config
	config.Discard = nats.DiscardNew
	config.MaxBytes = maxBytes
	if _, err := js.UpdateStream(&config); err != nil {
		return fmt.Errorf("update NATS stream: %w", err)
	}
	return nil
}

func (c *NATSClient) Publish(subject string, data []byte) error {
	_, err := c.JetStream.Publish(subject, data)
	return err
}

func (c *NATSClient) Close() {
	c.Conn.Close()
}
