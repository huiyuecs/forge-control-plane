// Package demo contains synthetic fixtures, not measured infrastructure telemetry.
package demo

import _ "embed"

//go:embed snapshot.json
var Snapshot []byte
