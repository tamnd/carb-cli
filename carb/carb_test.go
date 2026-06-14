package carb_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/carb-cli/carb"
)

const intensityJSON = `{
  "data": [
    {
      "from": "2024-01-15T12:00Z",
      "to": "2024-01-15T12:30Z",
      "intensity": {
        "forecast": 215,
        "actual": 210,
        "index": "moderate"
      }
    }
  ]
}`

const generationJSON = `{
  "data": {
    "from": "2024-01-15T12:00Z",
    "to": "2024-01-15T12:30Z",
    "generationmix": [
      {"fuel": "gas", "perc": 35.2},
      {"fuel": "wind", "perc": 28.1},
      {"fuel": "nuclear", "perc": 18.4},
      {"fuel": "solar", "perc": 5.3}
    ]
  }
}`

const factorsJSON = `{
  "data": {
    "gas": 394,
    "coal": 937,
    "wind": 0,
    "nuclear": 0,
    "solar": 0
  }
}`

func newTestClient(srv *httptest.Server) *carb.Client {
	cfg := carb.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	return carb.NewClient(cfg)
}

func TestCurrentParsesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/intensity" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, intensityJSON)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].Index != "moderate" {
		t.Errorf("Index = %q, want moderate", items[0].Index)
	}
	if items[0].Forecast != 215 {
		t.Errorf("Forecast = %d, want 215", items[0].Forecast)
	}
	if items[0].Actual != 210 {
		t.Errorf("Actual = %d, want 210", items[0].Actual)
	}
}

func TestDateParsesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/intensity/date/2024-01-15" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, intensityJSON)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	items, err := c.Date(context.Background(), "2024-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].From != "2024-01-15T12:00Z" {
		t.Errorf("From = %q, want 2024-01-15T12:00Z", items[0].From)
	}
}

func TestGenerationParsesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/generation" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, generationJSON)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	gen, err := c.Generation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(gen.Mix) != 4 {
		t.Fatalf("len(Mix) = %d, want 4", len(gen.Mix))
	}
	if gen.Mix[0].Fuel != "gas" {
		t.Errorf("Mix[0].Fuel = %q, want gas", gen.Mix[0].Fuel)
	}
	if gen.Mix[0].Perc != 35.2 {
		t.Errorf("Mix[0].Perc = %v, want 35.2", gen.Mix[0].Perc)
	}
	if gen.From != "2024-01-15T12:00Z" {
		t.Errorf("From = %q, want 2024-01-15T12:00Z", gen.From)
	}
}

func TestFactorsParsesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/intensity/factors" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, factorsJSON)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	factors, err := c.Factors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(factors) != 5 {
		t.Fatalf("len(factors) = %d, want 5", len(factors))
	}
	// find gas factor
	var gasFound bool
	for _, f := range factors {
		if f.Fuel == "gas" {
			gasFound = true
			if f.Factor != 394 {
				t.Errorf("gas factor = %v, want 394", f.Factor)
			}
		}
	}
	if !gasFound {
		t.Error("gas factor not found in response")
	}
}

func TestRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, intensityJSON)
	}))
	defer srv.Close()

	cfg := carb.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 3
	c := carb.NewClient(cfg)

	_, err := c.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}

func TestUserAgentSent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, intensityJSON)
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, _ = c.Current(context.Background())
	if gotUA == "" {
		t.Error("User-Agent not sent")
	}
}
