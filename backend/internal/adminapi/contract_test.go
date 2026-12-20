package adminapi

import (
	"net/http/httptest"
	"testing"
)

// TestRoutesAreInContract: every admin route the handler serves is an operation of contracts/openapi.yaml, so the
// response validation in the other tests never silently skips one.
func TestRoutesAreInContract(t *testing.T) {
	r := spec(t)
	check := func(method, path string) {
		if _, _, err := r.FindRoute(httptest.NewRequest(method, path, nil)); err != nil {
			t.Errorf("%s %s: %v", method, path, err)
		}
	}
	check("POST", v1+"/session")
	for _, rt := range adminRoutes {
		check(rt.method, rt.path)
	}
}
