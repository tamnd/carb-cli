// Package carb is the library behind the carb command line:
// the HTTP client, request shaping, and the typed data models for the
// UK Carbon Intensity API (api.carbonintensity.org.uk). No API key required.
package carb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Host is the API host this client talks to.
const Host = "api.carbonintensity.org.uk"

// Config holds all tunable parameters for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://api.carbonintensity.org.uk",
		UserAgent: "carb-cli/0.1.0 (github.com/tamnd/carb-cli)",
		Rate:      200 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the Carbon Intensity API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Intensity is one carbon intensity reading.
type Intensity struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Forecast int    `json:"forecast,omitempty"`
	Actual   int    `json:"actual,omitempty"`
	Index    string `json:"index"`
}

// GenFuel is one fuel type in the generation mix.
type GenFuel struct {
	Fuel string  `json:"fuel"`
	Perc float64 `json:"perc"`
}

// Generation is the current generation mix.
type Generation struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	Mix  []GenFuel `json:"mix"`
}

// Factor is a carbon intensity factor for a fuel type.
type Factor struct {
	Fuel   string  `json:"fuel"`
	Factor float64 `json:"factor"`
}

// --- wire types ---

type wireIntensityEntry struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Intensity struct {
		Forecast int    `json:"forecast"`
		Actual   int    `json:"actual"`
		Index    string `json:"index"`
	} `json:"intensity"`
}

type wireIntensityResp struct {
	Data []wireIntensityEntry `json:"data"`
}

type wireGenResp struct {
	Data struct {
		From          string    `json:"from"`
		To            string    `json:"to"`
		GenerationMix []GenFuel `json:"generationmix"`
	} `json:"data"`
}

type wireFactorsResp struct {
	Data map[string]float64 `json:"data"`
}

// Current fetches the current national carbon intensity.
func (c *Client) Current(ctx context.Context) ([]Intensity, error) {
	url := c.cfg.BaseURL + "/intensity"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp wireIntensityResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode intensity: %w", err)
	}
	return intensityFromWire(resp.Data), nil
}

// Date fetches all 30-min intensity periods for a given date (YYYY-MM-DD).
func (c *Client) Date(ctx context.Context, date string) ([]Intensity, error) {
	url := fmt.Sprintf("%s/intensity/date/%s", c.cfg.BaseURL, date)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp wireIntensityResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode intensity date: %w", err)
	}
	return intensityFromWire(resp.Data), nil
}

// Generation fetches the current generation mix.
func (c *Client) Generation(ctx context.Context) (*Generation, error) {
	url := c.cfg.BaseURL + "/generation"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp wireGenResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode generation: %w", err)
	}
	return &Generation{
		From: resp.Data.From,
		To:   resp.Data.To,
		Mix:  resp.Data.GenerationMix,
	}, nil
}

// Factors fetches carbon intensity factors by fuel type.
func (c *Client) Factors(ctx context.Context) ([]Factor, error) {
	url := c.cfg.BaseURL + "/intensity/factors"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp wireFactorsResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode factors: %w", err)
	}
	out := make([]Factor, 0, len(resp.Data))
	for fuel, factor := range resp.Data {
		out = append(out, Factor{Fuel: fuel, Factor: factor})
	}
	return out, nil
}

func intensityFromWire(entries []wireIntensityEntry) []Intensity {
	out := make([]Intensity, len(entries))
	for i, e := range entries {
		out[i] = Intensity{
			From:     e.From,
			To:       e.To,
			Forecast: e.Intensity.Forecast,
			Actual:   e.Intensity.Actual,
			Index:    e.Intensity.Index,
		}
	}
	return out
}

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return b, err != nil, err
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
