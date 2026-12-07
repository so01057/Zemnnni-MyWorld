// Package health serves GET /health with {"status":"UP"}, the same body as the Java
// HealthController. Kubernetes probes and the gateway's /<service>/health routes call it.
package health

import (
	"encoding/json"
	"net/http"
)

// Handler answers {"status":"UP"}.
func Handler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "UP"})
}
