package agify_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/agify-cli/agify"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *agify.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	cfg := agify.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return agify.NewClient(cfg)
}

func TestPredict_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Michael" {
			t.Errorf("expected name=Michael, got %q", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"count":311558,"name":"Michael","age":57}`))
	})
	p, err := c.Predict(context.Background(), "Michael", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Michael" {
		t.Errorf("Name = %q, want %q", p.Name, "Michael")
	}
	if p.Age != 57 {
		t.Errorf("Age = %d, want 57", p.Age)
	}
	if p.Count != 311558 {
		t.Errorf("Count = %d, want 311558", p.Count)
	}
}

func TestPredict_country(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("country_id") != "US" {
			t.Errorf("expected country_id=US, got %q", r.URL.Query().Get("country_id"))
		}
		_, _ = w.Write([]byte(`{"count":25000,"name":"John","age":55,"country_id":"US"}`))
	})
	p, err := c.Predict(context.Background(), "John", "US")
	if err != nil {
		t.Fatal(err)
	}
	if p.Country != "US" {
		t.Errorf("Country = %q, want %q", p.Country, "US")
	}
	if p.Age != 55 {
		t.Errorf("Age = %d, want 55", p.Age)
	}
}

func TestBatch_multiple(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		names := r.Form["name[]"]
		if len(names) != 2 {
			t.Errorf("expected 2 names in batch, got %d: %v", len(names), names)
		}
		_, _ = w.Write([]byte(`[{"count":10000,"name":"alice","age":30},{"count":8000,"name":"bob","age":35}]`))
	})
	ps, err := c.Batch(context.Background(), []string{"alice", "bob"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("got %d predictions, want 2", len(ps))
	}
	if ps[0].Name != "alice" || ps[0].Age != 30 {
		t.Errorf("ps[0] = %+v, want {alice 30 ...}", ps[0])
	}
	if ps[1].Name != "bob" || ps[1].Age != 35 {
		t.Errorf("ps[1] = %+v, want {bob 35 ...}", ps[1])
	}
}

func TestPredict_retry503(t *testing.T) {
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"count":1000,"name":"retry","age":25}`))
	}))
	defer ts.Close()

	cfg := agify.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := agify.NewClient(cfg)

	start := time.Now()
	p, err := c.Predict(context.Background(), "retry", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Age != 25 {
		t.Errorf("Age = %d, want 25", p.Age)
	}
	if hits != 3 {
		t.Errorf("server hits = %d, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestPredict_http404(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := c.Predict(context.Background(), "nobody", "")
	if err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestPredict_userAgent(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent header")
		}
		_, _ = w.Write([]byte(`{"count":1,"name":"test","age":20}`))
	})
	_, err := c.Predict(context.Background(), "test", "")
	if err != nil {
		t.Fatal(err)
	}
}

func TestBatch_empty(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`[]`))
	})
	ps, err := c.Batch(context.Background(), []string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 0 {
		t.Errorf("expected 0 predictions, got %d", len(ps))
	}
	if called {
		t.Error("expected no network call for empty batch")
	}
}
