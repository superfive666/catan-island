package e2e

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

var (
	specOnce   sync.Once
	specRouter routers.Router
	specErr    error
)

// router loads contracts/openapi.yaml once; every response in the suite is validated against it.
func router(t *testing.T) routers.Router {
	t.Helper()
	specOnce.Do(func() {
		var spec *openapi3.T
		spec, specErr = openapi3.NewLoader().LoadFromFile("../contracts/openapi.yaml")
		if specErr != nil {
			return
		}
		spec.Servers = openapi3.Servers{{URL: "/"}} // match any host:port
		specRouter, specErr = gorillamux.NewRouter(spec)
	})
	if specErr != nil {
		t.Fatalf("load openapi spec: %v", specErr)
	}
	return specRouter
}

// get performs a GET and validates the response against the contract.
func get(t *testing.T, path string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	route, params, err := router(t).FindRoute(req)
	if err != nil {
		t.Fatalf("GET %s: no route in openapi.yaml: %v", path, err)
	}
	in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: res.StatusCode,
		Header: res.Header, Body: io.NopCloser(bytes.NewReader(body))}
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Errorf("GET %s: response violates the contract: %v", path, err)
	}
	return res.StatusCode, body
}

func TestHealth(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz"} {
		if code, body := get(t, path); code != http.StatusOK {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}

func TestAuthConfigAdvertisesDevLogin(t *testing.T) {
	code, body := get(t, "/api/v1/auth/config")
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"dev_login_enabled":true`)) {
		t.Fatalf("auth config: %d %s", code, body)
	}
}

// TestIslandIsTheContract checks the server serves contracts/island.json byte for byte.
func TestIslandIsTheContract(t *testing.T) {
	want, err := os.ReadFile("../contracts/island.json")
	if err != nil {
		t.Fatal(err)
	}
	code, body := get(t, "/api/v1/island")
	if code != http.StatusOK || !bytes.Equal(body, want) {
		t.Fatalf("island: %d, %d bytes (want %d)", code, len(body), len(want))
	}
}

func TestAppLatestIsContractShaped(t *testing.T) {
	// 200 with a built APK, 404 without; both must match the contract.
	if code, body := get(t, "/api/v1/app/latest"); code != http.StatusOK && code != http.StatusNotFound {
		t.Fatalf("app/latest: %d %s", code, body)
	}
}
