package metrics

type BaseMetric struct {
	id    string
	label string
}

func (b BaseMetric) ID() string {
	return b.id
}

func (b BaseMetric) Label() string {
	return b.label
}

func NewMetric(id, label string) BaseMetric {
	return BaseMetric{id: id, label: label}
}
