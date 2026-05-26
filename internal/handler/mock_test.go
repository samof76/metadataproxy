package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/roles"
)

func setupMockServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("MOCK_API", "true")
	t.Setenv("DEFAULT_ROLE", "test-role")
	t.Setenv("DEFAULT_ACCOUNT_ID", "123456789012")

	cfg := config.Load()
	roleSvc, err := roles.NewService(cfg)
	if err != nil {
		t.Fatalf("creating role service: %v", err)
	}
	router := NewRouter(cfg, roleSvc)
	return httptest.NewServer(router)
}

func TestMockRoot(t *testing.T) {
	srv := setupMockServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/latest/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

func TestMockInstanceID(t *testing.T) {
	srv := setupMockServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/latest/meta-data/instance-id")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	if body != "i-mockedid" {
		t.Errorf("expected i-mockedid, got %q", body)
	}
}

func TestMockAmiID(t *testing.T) {
	srv := setupMockServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/latest/meta-data/ami-id")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	if body != "ami-mockedami" {
		t.Errorf("expected ami-mockedami, got %q", body)
	}
}

func TestMockPlacementAZ(t *testing.T) {
	srv := setupMockServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/latest/meta-data/placement/availability-zone")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])

	if body != "us-east-1a" {
		t.Errorf("expected us-east-1a, got %q", body)
	}
}

func TestMockInstanceIdentityDocument(t *testing.T) {
	srv := setupMockServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/latest/dynamic/instance-identity/document")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var doc map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("decoding JSON: %v", err)
	}

	if doc["region"] != "us-east-1" {
		t.Errorf("expected region us-east-1, got %v", doc["region"])
	}
	if doc["instanceType"] != "t2.medium" {
		t.Errorf("expected instanceType t2.medium, got %v", doc["instanceType"])
	}
	if doc["instanceId"] != "i-mockedid" {
		t.Errorf("expected instanceId i-mockedid, got %v", doc["instanceId"])
	}
}
