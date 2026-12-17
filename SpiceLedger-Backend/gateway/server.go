package gateway

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/Asif-Faizal/SpiceLedger-Backend/control"
	"github.com/Asif-Faizal/SpiceLedger-Backend/gateway/graphql"
	"github.com/Asif-Faizal/SpiceLedger-Backend/gateway/rest"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// Dependencies holds live connections owned by the API gateway process.
type Dependencies struct {
	REST    *rest.Server
	GraphQL *graphql.Server
	Pulse   http.Handler // nil when PULSE_URL is not configured
	closers []func() error
}

// Close releases outbound gRPC connections.
func (d *Dependencies) Close() error {
	var first error
	for _, closeFn := range d.closers {
		if err := closeFn(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// NewDependencies wires REST and GraphQL gateways to upstream gRPC services.
func NewDependencies(cfg *util.Config, logger util.Logger) (*Dependencies, error) {
	restServer, err := rest.NewServer(
		cfg.ResolveAccountGrpcURL(),
		cfg.BasicAuthUser,
		cfg.BasicAuthPass,
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("rest gateway: %w", err)
	}

	gqlServer, err := graphql.NewServer(
		cfg.ResolveAccountGrpcURL(),
		cfg.ResolveMarketGrpcURL(),
		logger,
	)
	if err != nil {
		_ = restServer.Close()
		return nil, fmt.Errorf("graphql gateway: %w", err)
	}

	deps := &Dependencies{
		REST:    restServer,
		GraphQL: gqlServer,
		closers: []func() error{restServer.Close, gqlServer.Close},
	}

	if cfg.PulseURL != "" {
		verifier, err := control.NewControlClient(cfg.ResolveAccountGrpcURL())
		if err != nil {
			_ = deps.Close()
			return nil, fmt.Errorf("pulse verifier: %w", err)
		}
		deps.closers = append(deps.closers, func() error { verifier.Close(); return nil })
		proxy, err := NewPulseProxy(cfg.PulseURL, cfg.PulseInternalToken, cfg.JWTSecret, verifier, logger)
		if err != nil {
			_ = deps.Close()
			return nil, fmt.Errorf("pulse proxy: %w", err)
		}
		deps.Pulse = proxy
	}
	return deps, nil
}

// NewHandler returns the unified edge HTTP handler for REST + GraphQL on one port.
func NewHandler(deps *Dependencies) http.Handler {
	mux := http.NewServeMux()

	restHandler := rest.NewHandler(deps.REST)
	mux.Handle("/rest/", http.StripPrefix("/rest", restHandler))
	mux.Handle("/graphql", graphql.NewHandler(deps.GraphQL))
	mux.Handle("/playground", playground.Handler("SpiceLedger GraphQL", "/graphql"))
	if deps.Pulse != nil {
		mux.Handle(PulsePrefix+"/", deps.Pulse)
	} else {
		mux.HandleFunc(PulsePrefix+"/", func(w http.ResponseWriter, r *http.Request) {
			util.WriteJSONResponse(w, http.StatusServiceUnavailable, false, "pulse is not configured", nil)
		})
	}

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":{"service":"gateway","status":"operational"}}`))
	})

	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":{"ready":true}}`))
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/playground", http.StatusFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/rest") ||
			strings.HasPrefix(r.URL.Path, "/graphql") ||
			r.URL.Path == "/playground" ||
			strings.HasPrefix(r.URL.Path, PulsePrefix+"/") ||
			r.URL.Path == "/health" ||
			r.URL.Path == "/ready" {
			mux.ServeHTTP(w, r)
			return
		}
		util.WriteJSONResponse(w, http.StatusNotFound, false, "route not found", nil)
	})
}
