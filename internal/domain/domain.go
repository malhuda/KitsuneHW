// Package domain holds the provider-independent data contracts.
// No Wails, SQL, syscall or vendor SDK imports are allowed here.
package domain

import (
	"context"
	"time"
)

// Status describes the trustworthiness of a device or reading.
type Status string

const (
	StatusOK               Status = "ok"
	StatusStale            Status = "stale"
	StatusUnsupported      Status = "unsupported"
	StatusPermissionDenied Status = "permission_denied"
	StatusUnavailable      Status = "unavailable"
	StatusError            Status = "error"
)

// Device is a discovered hardware or software entity.
type Device struct {
	ID          string            `json:"id"`
	Category    string            `json:"category"`
	ParentID    string            `json:"parentId,omitempty"`
	DisplayName string            `json:"displayName"`
	Properties  map[string]string `json:"properties,omitempty"`
}

// Sensor is a discoverable metric channel. ID must be stable across runs:
// provider namespace + device identity + metric key + channel.
type Sensor struct {
	ID        string `json:"id"`
	DeviceID  string `json:"deviceId"`
	MetricKey string `json:"metricKey"`
	Channel   string `json:"channel,omitempty"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Source    string `json:"source"`
}

// Reading is one observation. Value is nil when unavailable: it is never zero
// as a stand-in for missing data.
type Reading struct {
	SensorID  string    `json:"sensorId"`
	Value     *float64  `json:"value"`
	Unit      string    `json:"unit"`
	Status    Status    `json:"status"`
	Source    string    `json:"source"`
	Timestamp time.Time `json:"timestamp"`
	Sequence  uint64    `json:"sequence"`
	Reason    string    `json:"reason,omitempty"`
}

// Capability is a runtime, per-provider claim about what the OS actually allows
// on this machine. Platform-level support is not enough.
type Capability struct {
	ID     string `json:"id"`
	Status Status `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// DiscoveryResult may be partial: per-item errors are reported separately.
type DiscoveryResult struct {
	Devices      []Device
	Sensors      []Sensor
	Capabilities []Capability
	Errors       []string
}

// SampleBatch may be partial for the same reason.
type SampleBatch struct {
	Readings []Reading
	Errors   []string
}

// Provider is the read-only collector contract.
type Provider interface {
	ID() string
	Discover(ctx context.Context) (DiscoveryResult, error)
	// Sample collects the given sensor IDs, or every known sensor when ids is nil.
	Sample(ctx context.Context, ids []string) (SampleBatch, error)
	Capabilities(ctx context.Context) ([]Capability, error)
	Close() error
}

// Float returns a pointer to v for Reading.Value.
func Float(v float64) *float64 { return &v }
