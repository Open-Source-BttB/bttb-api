package reporting

import "fmt"

var registry = map[string]Metric{}

func RegisterMetric(metric Metric) error {
	if metric == nil {
		return fmt.Errorf("reporting: metric is nil")
	}
	key := metric.Key()
	if key == "" {
		return fmt.Errorf("reporting: metric key is required")
	}
	if _, exists := registry[key]; exists {
		return fmt.Errorf("reporting: metric %q already registered", key)
	}
	registry[key] = metric
	return nil
}

func GetMetric(key string) (Metric, bool) {
	metric, ok := registry[key]
	return metric, ok
}

func ListMetrics() []Metric {
	metrics := make([]Metric, 0, len(registry))
	for _, metric := range registry {
		metrics = append(metrics, metric)
	}
	return metrics
}
