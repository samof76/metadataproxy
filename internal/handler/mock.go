package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/roles"
)

func registerMockRoutes(mux *http.ServeMux, cfg *config.Config, roleSvc *roles.Service) {
	// Root routes
	mux.HandleFunc("GET /{api_version}/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "meta-data")
	})

	// meta-data listing
	mux.HandleFunc("GET /{api_version}/meta-data/", func(w http.ResponseWriter, r *http.Request) {
		items := []string{
			"ami-id", "ami-launch-index", "ami-manifest-path",
			"block-device-mapping/", "hostname", "iam/", "instance-action",
			"instance-id", "instance-type", "local-hostname", "local-ipv4",
			"mac", "metrics/", "network/", "placement/", "profile",
			"public-hostname", "public-ipv4", "public-keys/", "reservation-id",
			"security-groups", "services/",
		}
		fmt.Fprint(w, strings.Join(items, "\n"))
	})

	// Simple meta-data endpoints
	mux.HandleFunc("GET /{api_version}/meta-data/ami-id", staticHandler("ami-mockedami"))
	mux.HandleFunc("GET /{api_version}/meta-data/ami-launch-index", staticHandler("0"))
	mux.HandleFunc("GET /{api_version}/meta-data/ami-manifest-path", staticHandler("(unknown)"))

	// Block device mapping
	mux.HandleFunc("GET /{api_version}/meta-data/block-device-mapping/", staticHandler("ami\nroot"))
	mux.HandleFunc("GET /{api_version}/meta-data/block-device-mapping/ami", staticHandler("/dev/sda1"))
	mux.HandleFunc("GET /{api_version}/meta-data/block-device-mapping/root", staticHandler("/dev/sda1"))

	// Hostname
	mux.HandleFunc("GET /{api_version}/meta-data/hostname", staticHandler("mocked.internal"))

	// IAM
	mux.HandleFunc("GET /{api_version}/meta-data/iam/", staticHandler("info\nsecurity-credentials/"))

	mux.HandleFunc("GET /{api_version}/meta-data/iam/info", func(w http.ResponseWriter, r *http.Request) {
		iamInfoHandler(w, r, roleSvc)
	})
	mux.HandleFunc("GET /{api_version}/meta-data/iam/info/{junk...}", func(w http.ResponseWriter, r *http.Request) {
		iamInfoHandler(w, r, roleSvc)
	})

	mux.HandleFunc("GET /{api_version}/meta-data/iam/security-credentials/{role...}", func(w http.ResponseWriter, r *http.Request) {
		role := strings.TrimSuffix(r.PathValue("role"), "/")
		if role == "" {
			params, _ := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), "")
			if params == nil || params.Name == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, params.Name)
			return
		}
		params, err := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), role)
		if err != nil {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		creds, err := roleSvc.GetAssumedRoleCredentials(r.Context(), params)
		if err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		writeJSON(w, creds)
	})

	// Instance metadata
	mux.HandleFunc("GET /{api_version}/meta-data/instance-action", staticHandler("none"))
	mux.HandleFunc("GET /{api_version}/meta-data/instance-id", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "i-%s", cfg.MockedInstanceID)
	})
	mux.HandleFunc("GET /{api_version}/meta-data/instance-type", staticHandler("t2.medium"))
	mux.HandleFunc("GET /{api_version}/meta-data/mac", staticHandler("AE-30-76-CE-38-62"))

	// Metrics
	mux.HandleFunc("GET /{api_version}/meta-data/metrics/", staticHandler("vhostmd"))
	mux.HandleFunc("GET /{api_version}/meta-data/metrics/vhostmd", staticHandler(`<?xml version="1.0" encoding="UTF-8"?>`))

	// Network
	mux.HandleFunc("GET /{api_version}/meta-data/network/", staticHandler("interfaces/"))
	mux.HandleFunc("GET /{api_version}/meta-data/network/interfaces/", staticHandler("macs/"))
	mux.HandleFunc("GET /{api_version}/meta-data/network/interfaces/macs/", staticHandler("AE:30:76:CE:38:62/"))

	macPrefix := "GET /{api_version}/meta-data/network/interfaces/macs/AE:30:76:CE:38:62"
	mux.HandleFunc(macPrefix+"/", func(w http.ResponseWriter, r *http.Request) {
		info := []string{
			"device-number", "interface-id", "ipv4-associations/",
			"local-hostname", "local-ipv4s", "mac", "owner-id", "public-hostname",
			"public-ipv4s", "security-group-ids", "security-groups", "subnet-id",
			"subnet-ipv4-cidr-block", "vpc-id", "vpc-ipv4-cidr-block",
		}
		fmt.Fprint(w, strings.Join(info, "\n"))
	})
	mux.HandleFunc(macPrefix+"/device-number", staticHandler("0"))
	mux.HandleFunc(macPrefix+"/interface-id", staticHandler("eni-1234"))
	mux.HandleFunc(macPrefix+"/ipv4-associations/", staticHandler("127.255.0.1"))
	mux.HandleFunc(macPrefix+"/local-hostname", staticHandler("mocked.internal"))
	mux.HandleFunc(macPrefix+"/local-ipv4s", staticHandler("mocked.internal"))
	mux.HandleFunc(macPrefix+"/mac", staticHandler("AE:30:76:CE:38:62"))
	mux.HandleFunc(macPrefix+"/owner-id", staticHandler("12345"))
	mux.HandleFunc(macPrefix+"/public-hostname", staticHandler("mocked.internal"))
	mux.HandleFunc(macPrefix+"/public-ipv4s", staticHandler("127.255.0.1"))
	mux.HandleFunc(macPrefix+"/security-group-ids", staticHandler("sg-1234"))
	mux.HandleFunc(macPrefix+"/security-groups", staticHandler("default"))
	mux.HandleFunc(macPrefix+"/subnet-id", staticHandler("subnet-1234"))
	mux.HandleFunc(macPrefix+"/subnet-ipv4-cidr-block", staticHandler("127.255.0.0/20"))
	mux.HandleFunc(macPrefix+"/vpc-id", staticHandler("vpc-1234"))
	mux.HandleFunc(macPrefix+"/vpc-ipv4-cidr-block", staticHandler("127.255.0.0/16"))

	// Placement
	mux.HandleFunc("GET /{api_version}/meta-data/placement/", staticHandler("availability-zone"))
	mux.HandleFunc("GET /{api_version}/meta-data/placement/availability-zone", staticHandler("us-east-1a"))

	// Profile
	mux.HandleFunc("GET /{api_version}/meta-data/profile", staticHandler("default-hvm"))

	// Public
	mux.HandleFunc("GET /{api_version}/meta-data/public-hostname", staticHandler("mocked.internal"))
	mux.HandleFunc("GET /{api_version}/meta-data/public-ipv4", staticHandler("127.255.0.1"))
	mux.HandleFunc("GET /{api_version}/meta-data/public-keys/", staticHandler("0=boot"))

	// Reservation & security
	mux.HandleFunc("GET /{api_version}/meta-data/reservation-id", staticHandler("r-1234"))
	mux.HandleFunc("GET /{api_version}/meta-data/security-groups", staticHandler("default"))

	// Services
	mux.HandleFunc("GET /{api_version}/meta-data/services/", staticHandler("domain"))
	mux.HandleFunc("GET /{api_version}/meta-data/services/domain", staticHandler("amazonaws.com"))

	// Dynamic
	mux.HandleFunc("GET /{api_version}/dynamic/", staticHandler("instance-identity/\nfws/\n"))
	mux.HandleFunc("GET /{api_version}/dynamic/instance-identity/", staticHandler("document\npkcs7\nsignature\ndsa2048"))

	mux.HandleFunc("GET /{api_version}/dynamic/instance-identity/document", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC()
		doc := map[string]interface{}{
			"privateIp":          "127.255.0.1",
			"devpayProductCodes": nil,
			"availabilityZone":   "us-east-1a",
			"version":            "2010-08-31",
			"accountId":          "1234",
			"instanceId":         fmt.Sprintf("i-%s", cfg.MockedInstanceID),
			"billingProducts":    nil,
			"instanceType":       "t2.medium",
			"pendingTime":        now.Format("2006-01-02T15:04:05Z"),
			"imageId":            "ami-1234",
			"kernelId":           nil,
			"ramdiskId":          nil,
			"architecture":       "x86_64",
			"region":             "us-east-1",
		}
		writeJSON(w, doc)
	})

	mux.HandleFunc("GET /{api_version}/dynamic/instance-identity/pkcs7", staticHandler("mocked"))
	mux.HandleFunc("GET /{api_version}/dynamic/instance-identity/signature", staticHandler("mocked"))
	mux.HandleFunc("GET /{api_version}/dynamic/instance-identity/dsa2048", staticHandler("mocked"))

	// FWS
	mux.HandleFunc("GET /{api_version}/dynamic/fws/", staticHandler("instance-monitoring\n"))
	mux.HandleFunc("GET /{api_version}/dynamic/fws/instance-monitoring", staticHandler("enabled"))

	// Local IPv4
	mux.HandleFunc("GET /{api_version}/meta-data/local-hostname", staticHandler("mocked.internal"))
	mux.HandleFunc("GET /{api_version}/meta-data/local-ipv4", staticHandler("127.255.0.1"))
}

func iamInfoHandler(w http.ResponseWriter, r *http.Request, roleSvc *roles.Service) {
	params, _ := roleSvc.GetRoleParamsFromIP(r.Context(), clientIP(r), "")
	if params == nil || params.Name == "" {
		http.NotFound(w, r)
		return
	}
	info, err := roleSvc.GetRoleInfo(r.Context(), params)
	if err != nil || info == nil {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, info)
}

func staticHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, body)
	}
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func clientIP(r *http.Request) string {
	host, _, ok := strings.Cut(r.RemoteAddr, ":")
	if !ok {
		return r.RemoteAddr
	}
	return host
}
