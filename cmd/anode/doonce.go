package main

import (
	"sync"
)

type ResettableOnce struct {
    mu   sync.Mutex
    done bool
}

func (o *ResettableOnce) Do(f func()) {
    o.mu.Lock()
    defer o.mu.Unlock()
    if o.done {
        return
    }
    f()
    o.done = true
}

func (o *ResettableOnce) Reset() {
    o.mu.Lock()
    defer o.mu.Unlock()
    o.done = false
}