// Package agify is the library behind the agify command line:
// the HTTP client, request shaping, and the typed data models for the
// Agify.io family of name-prediction APIs (Agify, Genderize, Nationalize).
//
// The Client is the spine every command shares. It sets a real User-Agent,
// paces requests so a busy session stays polite, and retries the transient
// failures (5xx) that any public API throws under load.
package agify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Config holds all tuneable parameters for a Client.
type Config struct {
	AgifyURL       string
	GenderizeURL   string
	NationalizeURL string
	UserAgent      string
	Rate           time.Duration
	Timeout        time.Duration
	Retries        int
}

// DefaultConfig returns the production configuration for the Agify.io family.
func DefaultConfig() Config {
	return Config{
		AgifyURL:       "https://api.agify.io",
		GenderizeURL:   "https://api.genderize.io",
		NationalizeURL: "https://api.nationalize.io",
		UserAgent:      "agify-cli/0.1.0 (github.com/tamnd/agify-cli)",
		Rate:           200 * time.Millisecond,
		Timeout:        30 * time.Second,
		Retries:        3,
	}
}

// AgeResult is the age prediction for one first name.
type AgeResult struct {
	Name    string `json:"name"`
	Age     int    `json:"age"`
	Count   int    `json:"count"`
	Country string `json:"country_id,omitempty"`
}

// GenderResult is the gender prediction for one first name.
type GenderResult struct {
	Name        string  `json:"name"`
	Gender      string  `json:"gender"`
	Probability float64 `json:"probability"`
	Count       int     `json:"count"`
	Country     string  `json:"country_id,omitempty"`
}

// CountryProb is one entry in a NationalityResult.
type CountryProb struct {
	CountryID   string  `json:"country_id"`
	Probability float64 `json:"probability"`
}

// NationalityResult is the nationality prediction for one first name.
type NationalityResult struct {
	Name      string        `json:"name"`
	Count     int           `json:"count"`
	Countries []CountryProb `json:"country"`
}

// Client talks to the Agify.io API family over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured from cfg.
func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// PredictAge returns the age prediction for a single first name.
// country is an ISO 3166-1 alpha-2 code (e.g. "US") or empty for global.
func (c *Client) PredictAge(ctx context.Context, name, country string) (*AgeResult, error) {
	u := c.buildURL(c.cfg.AgifyURL, name, country)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var r AgeResult
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("agify: decode age response: %w", err)
	}
	return &r, nil
}

// BatchAge returns age predictions for up to 10 names in one request.
func (c *Client) BatchAge(ctx context.Context, names []string, country string) ([]AgeResult, error) {
	if len(names) == 0 {
		return nil, nil
	}
	u := c.buildBatchURL(c.cfg.AgifyURL, names, country)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var rs []AgeResult
	if err := json.Unmarshal(body, &rs); err != nil {
		return nil, fmt.Errorf("agify: decode batch age response: %w", err)
	}
	return rs, nil
}

// PredictGender returns the gender prediction for a single first name.
// country is an ISO 3166-1 alpha-2 code or empty for global.
func (c *Client) PredictGender(ctx context.Context, name, country string) (*GenderResult, error) {
	u := c.buildURL(c.cfg.GenderizeURL, name, country)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var r GenderResult
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("agify: decode gender response: %w", err)
	}
	return &r, nil
}

// BatchGender returns gender predictions for up to 10 names in one request.
func (c *Client) BatchGender(ctx context.Context, names []string, country string) ([]GenderResult, error) {
	if len(names) == 0 {
		return nil, nil
	}
	u := c.buildBatchURL(c.cfg.GenderizeURL, names, country)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var rs []GenderResult
	if err := json.Unmarshal(body, &rs); err != nil {
		return nil, fmt.Errorf("agify: decode batch gender response: %w", err)
	}
	return rs, nil
}

// PredictNationality returns the nationality prediction for a single first name.
func (c *Client) PredictNationality(ctx context.Context, name string) (*NationalityResult, error) {
	u := c.buildURL(c.cfg.NationalizeURL, name, "")
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var r NationalityResult
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("agify: decode nationality response: %w", err)
	}
	return &r, nil
}

// buildURL constructs a single-name query URL for the given base.
func (c *Client) buildURL(base, name, country string) string {
	params := url.Values{}
	params.Set("name", name)
	if country != "" {
		params.Set("country_id", country)
	}
	return base + "?" + params.Encode()
}

// buildBatchURL constructs a batch query URL for the given base.
func (c *Client) buildBatchURL(base string, names []string, country string) string {
	params := url.Values{}
	for _, n := range names {
		params.Add("name[]", n)
	}
	if country != "" {
		params.Set("country_id", country)
	}
	return base + "?" + params.Encode()
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, u)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("agify: get %s: %w", u, lastErr)
}

func (c *Client) do(ctx context.Context, u string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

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
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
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
