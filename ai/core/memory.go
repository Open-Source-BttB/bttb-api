package core

type MemoryBackend interface {
	// Add adds any number of messages to the memory storer backend
	Add(m ...*Message) error

	AddOne(m *Message) error

	Update(m *Message) error

	GetByID(id int64) (*Message, error)

	// GetMaxN gets the backend's last N messages
	GetMaxN(n int) ([]*Message, error)

	// Dump gets the backends last dump of messages
	Dump() ([]*Message, error)

	// Prune
	Prune()
}
