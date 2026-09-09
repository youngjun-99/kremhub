// Package registryevents provides a small non-blocking bridge from registry
// mutation handlers to optional console background integrations.
package registryevents

import (
	"sync"
	"time"
)

type Event struct {
	Type       string    `json:"type"`
	Repository string    `json:"repository,omitempty"`
	Reference  string    `json:"reference,omitempty"`
	Digest     string    `json:"digest,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	OccurredAt time.Time `json:"occurredAt"`
}

var dispatcher struct {
	sync.RWMutex
	fns []func(Event)
}

func Register(fn func(Event)) {
	dispatcher.Lock()
	dispatcher.fns = append(dispatcher.fns, fn)
	dispatcher.Unlock()
}

func Emit(event Event) {
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	dispatcher.RLock()
	fns := append([]func(Event){}, dispatcher.fns...)
	dispatcher.RUnlock()
	for _, fn := range fns {
		go fn(event)
	}
}
