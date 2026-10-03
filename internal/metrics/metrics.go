package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	AgentsOnline = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "c2forge_agents_online",
		Help: "Number of online agents",
	})

	TasksTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "c2forge_tasks_total",
		Help: "Total tasks dispatched",
	})

	TasksSucceeded = promauto.NewCounter(prometheus.CounterOpts{
		Name: "c2forge_tasks_succeeded",
		Help: "Tasks completed successfully",
	})

	TasksFailed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "c2forge_tasks_failed",
		Help: "Tasks failed",
	})

	TaskDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "c2forge_task_duration_seconds",
		Help:    "Task execution duration",
		Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30},
	})

	HeartbeatLatency = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "c2forge_heartbeat_latency_seconds",
		Help:    "Heartbeat round-trip latency",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 5},
	})

	ConnectionsTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "c2forge_connections_total",
		Help: "Total agent connections",
	})
)
