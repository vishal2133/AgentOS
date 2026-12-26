package main

import "testing"

func TestRestrictedRoutes(t *testing.T) {
	t.Setenv("AGENTOS_RESTRICTED", "1")
	r := newRouter(nil, nil)
	for _, route := range []string{"preview", "confirm", "plan", "chat"} {
		if runRequest(r, "POST", "/v1/desktop/"+route, "", "", "").Code != 404 {
			t.Fatal("desktop exposed")
		}
	}
	for _, path := range []string{"/v1/agents", "/v1/agents/123/runs", "/v1/api-keys", "/v1/runs/123/resume", "/v1/tools", "/v1/audit", "/v1/metrics"} {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			code := runRequest(r, method, path, "", "", "").Code
			if code != 404 && code != 405 {
				t.Fatalf("exposed %s %s: %d", method, path, code)
			}
		}
	}
	if runRequest(r, "POST", "/v1/demo/run", "", "", "").Code != 401 {
		t.Fatal("unauthenticated submission")
	}
}
