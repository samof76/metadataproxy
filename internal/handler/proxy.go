package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/roles"
)

func registerProxyRoutes(mux *http.ServeMux, cfg *config.Config, roleSvc *roles.Service) {
	// IAM info
	mux.HandleFunc("GET /{api_version}/meta-data/iam/info", func(w http.ResponseWriter, r *http.Request) {
		proxyIAMInfo(w, r, cfg, roleSvc)
	})
	mux.HandleFunc("GET /{api_version}/meta-data/iam/info/{junk...}", func(w http.ResponseWriter, r *http.Request) {
		proxyIAMInfo(w, r, cfg, roleSvc)
	})

	// IAM security-credentials (role name or STS credentials)
	mux.HandleFunc("GET /{api_version}/meta-data/iam/security-credentials/{role...}", func(w http.ResponseWriter, r *http.Request) {
		apiVersion := r.PathValue("api_version")
		if !supportsIAM(apiVersion) {
			passthrough(w, r, cfg)
			return
		}
		requestedRole := strings.TrimSuffix(r.PathValue("role"), "/")
		if requestedRole == "" {
			params, _ := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), "")
			if params == nil || params.Name == "" {
				slog.Error("role name not found, returning 404")
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, params.Name)
			return
		}
		params, err := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), requestedRole)
		if err != nil {
			slog.Error("role mismatch", "requested", requestedRole, "error", err)
			http.NotFound(w, r)
			return
		}
		creds, err := roleSvc.GetAssumedRoleCredentials(r.Context(), params)
		if err != nil {
			slog.Error("assuming role", "role", params.Name, "error", err)
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(creds)
	})

	// Catch-all passthrough
	mux.HandleFunc("GET /{path...}", func(w http.ResponseWriter, r *http.Request) {
		passthrough(w, r, cfg)
	})
}

func proxyIAMInfo(w http.ResponseWriter, r *http.Request, cfg *config.Config, roleSvc *roles.Service) {
	apiVersion := r.PathValue("api_version")
	if !supportsIAM(apiVersion) {
		passthrough(w, r, cfg)
		return
	}
	params, _ := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), "")
	if params == nil || params.Name == "" {
		slog.Error("role name not found, returning 404")
		http.NotFound(w, r)
		return
	}
	info, err := roleSvc.GetRoleInfo(r.Context(), params)
	if err != nil || info == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}

func passthrough(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	url := fmt.Sprintf("%s%s", cfg.MetadataURL, r.URL.Path)
	resp, err := http.Get(url)
	if err != nil {
		slog.Error("passthrough request failed", "url", url, "error", err)
		http.Error(w, "upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func supportsIAM(version string) bool {
	return version >= "2012-01-12"
}
