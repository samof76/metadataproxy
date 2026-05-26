package handler

import (
	"net/http"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/roles"
)

func NewRouter(cfg *config.Config, roleSvc *roles.Service) http.Handler {
	mux := http.NewServeMux()

	if cfg.MockAPI {
		registerMockRoutes(mux, cfg, roleSvc)
	} else {
		registerProxyRoutes(mux, cfg, roleSvc)
	}

	return mux
}
