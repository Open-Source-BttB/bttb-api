package reporting

import "fmt"

type Registry struct {
	metrics map[string]MetricDefinition
}

func NewRegistry() *Registry {
	return &Registry{metrics: map[string]MetricDefinition{}}
}

func (r *Registry) Register(def MetricDefinition) error {
	if def == nil {
		return fmt.Errorf("reporting: metric definition is nil")
	}

	id := def.ID()
	if id == "" {
		return fmt.Errorf("reporting: metric id is required")
	}
	if _, exists := r.metrics[id]; exists {
		return fmt.Errorf("reporting: metric id %q already registered", id)
	}

	r.metrics[id] = def
	return nil
}

func (r *Registry) Get(id string) (MetricDefinition, bool) {
	def, ok := r.metrics[id]
	return def, ok
}

func (r *Registry) List() []MetricDefinition {
	list := make([]MetricDefinition, 0, len(r.metrics))
	for _, def := range r.metrics {
		list = append(list, def)
	}
	return list
}
