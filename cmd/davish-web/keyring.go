package main

import (
	"sync"

	"davish/internal/store"
)

// memoryKeyring holds the secrets until the process ends: a container has no
// OS keychain, and nothing is written in the clear instead (ADR 0061).
type memoryKeyring struct {
	mu sync.Mutex
	m  map[[2]string]string
}

func newMemoryKeyring() *memoryKeyring { return &memoryKeyring{m: map[[2]string]string{}} }

func (k *memoryKeyring) Set(service, user, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[[2]string{service, user}] = secret
	return nil
}

func (k *memoryKeyring) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	s, ok := k.m[[2]string{service, user}]
	if !ok {
		return "", store.ErrNoSecret
	}
	return s, nil
}

func (k *memoryKeyring) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	id := [2]string{service, user}
	if _, ok := k.m[id]; !ok {
		return store.ErrNoSecret
	}
	delete(k.m, id)
	return nil
}
