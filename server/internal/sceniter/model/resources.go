package model

// ResourceSample je živý vzorek nebo průměr intervalu. Chybějící údaj
// znamená mezeru v grafu, nikoli nulové vytížení.
type ResourceSample struct {
	At       int64    `json:"at"` // Unix ms
	CPU      *float64 `json:"cpu_percent,omitempty"`
	Memory   *float64 `json:"memory_bytes,omitempty"`
	Received *float64 `json:"rx_bytes_sec,omitempty"`
	Sent     *float64 `json:"tx_bytes_sec,omitempty"`
}
