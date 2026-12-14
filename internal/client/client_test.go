package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoSendsKeyAndMapsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "k" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path != "/api/v1/settings/radarr" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"id":0,"port":7878}]`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/", "k")
	var list []map[string]any
	if err := c.Do(context.Background(), http.MethodGet, "/settings/radarr", nil, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %v", list)
	}
	err := c.Do(context.Background(), http.MethodGet, "/settings/nope", nil, nil)
	if !IsNotFound(err) {
		t.Fatalf("want 404, got %v", err)
	}
	if err := New(srv.URL, "wrong").Do(context.Background(), http.MethodGet, "/settings/radarr", nil, nil); err == nil {
		t.Fatal("want 403 error")
	}
}
