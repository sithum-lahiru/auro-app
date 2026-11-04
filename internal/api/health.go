package api

import (
	"encoding/json"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/buildinfo"
)

// healthz answers with the contract's Health model (ADR-014). It doesn't reflect
// the issuer or the database, so neither outage takes the container down.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(generated.Health{
		Status:  generated.Ok,
		Service: "registry",
		Version: buildinfo.Version,
	})
}
