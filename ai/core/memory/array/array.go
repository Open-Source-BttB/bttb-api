package array

import (
	"bttb/ai/core"
	"fmt"
)

// ArrayMemoryBackend implements core.MemoryBackend
// with a simple, "in-memory" array of messages. This memory backend more or less
// operates like a queue where messages are stored first in, last out.
type ArrayMemoryBackend struct {
	mem []*core.Message
}

// NewArrayMemoryBackend returns a new ArrayMemoryBackend
func NewArrayMemoryBackend() *ArrayMemoryBackend {
	return &ArrayMemoryBackend{
		mem: []*core.Message{},
	}
}

func (a *ArrayMemoryBackend) GetByID(id int64) (*core.Message, error) {
	return nil, nil
}

// Add adds messages to the ArrayMemoryBackend using "append"
func (a *ArrayMemoryBackend) Add(m ...*core.Message) error {
	a.mem = append(a.mem, m...)
	return nil
}

// AddOne adds a message to the ArrayMemoryBackend using "append"
func (a *ArrayMemoryBackend) AddOne(m *core.Message) error {
	a.mem = append(a.mem, m)
	return nil
}

// Update updates a message in the ArrayMemoryBackend
func (a *ArrayMemoryBackend) Update(m *core.Message) error {
	for i, msg := range a.mem {
		if msg.ID == m.ID {
			a.mem[i] = m
			return nil
		}
	}
	return fmt.Errorf("message not found")
}

// GetMaxN returns the last N number of messages
func (a *ArrayMemoryBackend) GetMaxN(n int) ([]*core.Message, error) {
	if n > len(a.mem) {
		n = len(a.mem)
	}
	if n == 0 {
		return []*core.Message{}, nil
	}
	// Return the last n messages, not the first n
	return a.mem[len(a.mem)-n:], nil
}

// Dump returns the whole ArrayMemoryBackend array
func (a *ArrayMemoryBackend) Dump() ([]*core.Message, error) {
	return a.mem, nil
}

// Prune resets the array in the ArrayMemoryBackend
func (a *ArrayMemoryBackend) Prune() {
	a.mem = []*core.Message{}
}
