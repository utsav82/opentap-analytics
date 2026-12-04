package queue

import (
	"errors"
	"testing"

	"github.com/nats-io/nats.go"
)

type fakeStreamManager struct {
	info    *nats.StreamInfo
	addErr  error
	adds    int
	updates int
	updated nats.StreamConfig
}

func (f *fakeStreamManager) StreamInfo(_ string, _ ...nats.JSOpt) (*nats.StreamInfo, error) {
	if f.info == nil {
		return nil, nats.ErrStreamNotFound
	}
	return f.info, nil
}

func (f *fakeStreamManager) AddStream(cfg *nats.StreamConfig, _ ...nats.JSOpt) (*nats.StreamInfo, error) {
	f.adds++
	if f.addErr != nil {
		if errors.Is(f.addErr, nats.ErrStreamNameAlreadyInUse) {
			f.info = &nats.StreamInfo{Config: nats.StreamConfig{Name: cfg.Name, MaxBytes: cfg.MaxBytes, Discard: nats.DiscardOld}}
		}
		return nil, f.addErr
	}
	f.info = &nats.StreamInfo{Config: *cfg}
	return f.info, nil
}

func (f *fakeStreamManager) UpdateStream(cfg *nats.StreamConfig, _ ...nats.JSOpt) (*nats.StreamInfo, error) {
	f.updates++
	f.updated = *cfg
	f.info = &nats.StreamInfo{Config: *cfg}
	return f.info, nil
}

func TestEnsureStreamUsesDiscardNew(t *testing.T) {
	t.Run("new stream", func(t *testing.T) {
		manager := &fakeStreamManager{}
		if err := ensureStream(manager, "EVENTS", 1024); err != nil {
			t.Fatal(err)
		}
		if manager.adds != 1 || manager.updates != 0 || manager.info.Config.Discard != nats.DiscardNew || manager.info.Config.MaxBytes != 1024 {
			t.Fatalf("unexpected stream config: %+v", manager)
		}
	})

	for _, name := range []string{"existing stream", "concurrent creation"} {
		t.Run(name, func(t *testing.T) {
			manager := &fakeStreamManager{
				info: &nats.StreamInfo{Config: nats.StreamConfig{Name: "EVENTS", Description: "keep this", MaxBytes: 512, Discard: nats.DiscardOld}},
			}
			if name == "concurrent creation" {
				manager.info = nil
				manager.addErr = nats.ErrStreamNameAlreadyInUse
			}
			if err := ensureStream(manager, "EVENTS", 1024); err != nil {
				t.Fatal(err)
			}
			if manager.updates != 1 || manager.updated.Discard != nats.DiscardNew || manager.updated.MaxBytes != 1024 {
				t.Fatalf("existing stream was not updated: %+v", manager)
			}
			if name == "existing stream" && manager.updated.Description != "keep this" {
				t.Fatal("unrelated stream configuration was lost")
			}
		})
	}
}
