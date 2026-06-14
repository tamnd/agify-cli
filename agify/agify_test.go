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
	cfg.AgifyURL = ts.URL
	cfg.GenderizeURL = ts.URL
	cfg.NationalizeURL = ts.URL
	cfg.Rate = 0
	return agify.NewClient(cfg)
}

// --- age tests ---

func TestPredictAge_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Michael" {
			t.Errorf("expected name=Michael, got %q", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"count":311558,"name":"Michael","age":57}`))
	})
	p, err := c.PredictAge(context.Background(), "Michael", "")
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

func TestPredictAge_country(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("country_id") != "US" {
			t.Errorf("expected country_id=US, got %q", r.URL.Query().Get("country_id"))
		}
		_, _ = w.Write([]byte(`{"count":25000,"name":"John","age":55,"country_id":"US"}`))
	})
	p, err := c.PredictAge(context.Background(), "John", "US")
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

func TestPredictAge_retry503(t *testing.T) {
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
	cfg.AgifyURL = ts.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := agify.NewClient(cfg)

	start := time.Now()
	p, err := c.PredictAge(context.Background(), "retry", "")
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

func TestPredictAge_http404(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := c.PredictAge(context.Background(), "nobody", "")
	if err == nil {
		t.Fatal("expected error on 404, got nil")
	}
}

func TestPredictAge_userAgent(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent header")
		}
		_, _ = w.Write([]byte(`{"count":1,"name":"test","age":20}`))
	})
	_, err := c.PredictAge(context.Background(), "test", "")
	if err != nil {
		t.Fatal(err)
	}
}

// --- batch age tests ---

func TestBatchAge_multiple(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		names := r.Form["name[]"]
		if len(names) != 2 {
			t.Errorf("expected 2 names in batch, got %d: %v", len(names), names)
		}
		_, _ = w.Write([]byte(`[{"count":10000,"name":"alice","age":30},{"count":8000,"name":"bob","age":35}]`))
	})
	ps, err := c.BatchAge(context.Background(), []string{"alice", "bob"}, "")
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

func TestBatchAge_empty(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	ps, err := c.BatchAge(context.Background(), []string{}, "")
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

// --- gender tests ---

func TestPredictGender_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":181556,"gender":"male","probability":0.96,"name":"peter"}`))
	})
	r, err := c.PredictGender(context.Background(), "peter", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Gender != "male" {
		t.Errorf("Gender = %q, want male", r.Gender)
	}
	if r.Probability != 0.96 {
		t.Errorf("Probability = %f, want 0.96", r.Probability)
	}
	if r.Count != 181556 {
		t.Errorf("Count = %d, want 181556", r.Count)
	}
}

func TestPredictGender_country(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("country_id") != "DK" {
			t.Errorf("expected country_id=DK, got %q", r.URL.Query().Get("country_id"))
		}
		_, _ = w.Write([]byte(`{"count":5000,"gender":"male","probability":0.98,"name":"peter","country_id":"DK"}`))
	})
	r, err := c.PredictGender(context.Background(), "peter", "DK")
	if err != nil {
		t.Fatal(err)
	}
	if r.Country != "DK" {
		t.Errorf("Country = %q, want DK", r.Country)
	}
}

func TestBatchGender_multiple(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"alice","gender":"female","probability":0.98,"count":50000},{"name":"bob","gender":"male","probability":0.97,"count":45000}]`))
	})
	rs, err := c.BatchGender(context.Background(), []string{"alice", "bob"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("got %d results, want 2", len(rs))
	}
	if rs[0].Gender != "female" {
		t.Errorf("rs[0].Gender = %q, want female", rs[0].Gender)
	}
	if rs[1].Gender != "male" {
		t.Errorf("rs[1].Gender = %q, want male", rs[1].Gender)
	}
}

// --- nationality tests ---

func TestPredictNationality_basic(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":181556,"name":"peter","country":[{"country_id":"DK","probability":0.09},{"country_id":"US","probability":0.06}]}`))
	})
	r, err := c.PredictNationality(context.Background(), "peter")
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "peter" {
		t.Errorf("Name = %q, want peter", r.Name)
	}
	if len(r.Countries) != 2 {
		t.Fatalf("Countries len = %d, want 2", len(r.Countries))
	}
	if r.Countries[0].CountryID != "DK" {
		t.Errorf("Countries[0].CountryID = %q, want DK", r.Countries[0].CountryID)
	}
	if r.Countries[0].Probability != 0.09 {
		t.Errorf("Countries[0].Probability = %f, want 0.09", r.Countries[0].Probability)
	}
}

func TestPredictNationality_countriesNonEmpty(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":50000,"name":"maria","country":[{"country_id":"ES","probability":0.15},{"country_id":"MX","probability":0.12},{"country_id":"CO","probability":0.08}]}`))
	})
	r, err := c.PredictNationality(context.Background(), "maria")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Countries) == 0 {
		t.Error("Countries is empty, want non-empty")
	}
	if r.Count != 50000 {
		t.Errorf("Count = %d, want 50000", r.Count)
	}
}
