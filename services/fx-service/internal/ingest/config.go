// Package ingest pulls exchange rates from configured JSON APIs (a central bank,
// a bank's dealing rates, an aggregator) into the engine, each as its own source.
// The engine decides which of them count.
package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"payment-gateway/go-money"
)

// Source is one API. See rate-sources.example.json.
type Source struct {
	Name  string   `json:"name"`
	URL   string   `json:"url"`
	Every Duration `json:"every"`
	// Headers and Query are sent along; ${NAME} is read from the environment. A
	// key belongs in a header: Query is for APIs that take it nowhere else.
	Headers map[string]string `json:"headers"`
	Query   map[string]string `json:"query"`
	// When the API says its rates are from. One that does not say must admit it
	// (undated): its rates then count as new at every pull, however old they are.
	ObservedAt *TimeField  `json:"observedAt"`
	Undated    bool        `json:"undated"`
	Rates      []RateField `json:"rates"`
}

// RateField finds one pair in the answer.
type RateField struct {
	Pair    string   `json:"pair"`    // "USD_ETB": 1 USD = rate ETB
	Paths   []string `json:"paths"`   // the mean of these, e.g. buying and selling
	Over    string   `json:"over"`    // divided by this one: an API in EUR gives USD_ETB as ETB over USD
	Per     int64    `json:"per"`     // the rate is for this many units (default 1)
	Inverse bool     `json:"inverse"` // the API gives the reverse pair
}

// TimeField is a time in the answer; Layout is Go's, "unix" for seconds.
type TimeField struct {
	Path   string `json:"path"`
	Layout string `json:"layout"`
}

type Duration time.Duration

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	*d = Duration(v)
	return err
}

const minInterval = time.Minute

var errMissingKey = errors.New("its key is not in the environment")

// Load reads the sources from a file. An empty path means none.
func Load(path string) ([]Source, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(raw, os.LookupEnv)
}

// Parse checks the sources and fills in their headers from the environment. A
// source whose key is missing is left out: fewer sources can only mean fewer
// quotes, never a wrong one, and the service must start without it.
func Parse(raw []byte, env func(string) (string, bool)) ([]Source, error) {
	var sources []Source
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&sources); err != nil {
		return nil, fmt.Errorf("rate sources: %w", err)
	}
	seen := map[string]bool{}
	usable := make([]Source, 0, len(sources))
	for i := range sources {
		s := &sources[i]
		s.Name = strings.ToLower(strings.TrimSpace(s.Name))
		if s.Name == "" || seen[s.Name] {
			return nil, fmt.Errorf("rate source %d: a name of its own is required", i+1)
		}
		seen[s.Name] = true
		err := s.check(env)
		if errors.Is(err, errMissingKey) {
			log.Printf("[FX] source %s is off: %v", s.Name, err)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("rate source %s: %w", s.Name, err)
		}
		usable = append(usable, *s)
	}
	return usable, nil
}

func (s *Source) check(env func(string) (string, bool)) error {
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return errors.New("url must be https")
	}
	if time.Duration(s.Every) < minInterval {
		return fmt.Errorf("every must be at least %s", minInterval)
	}
	if (s.ObservedAt == nil) != s.Undated {
		return errors.New("give observedAt, or undated: true when the API has no time")
	}
	if s.ObservedAt != nil && (s.ObservedAt.Path == "" || s.ObservedAt.Layout == "") {
		return errors.New("observedAt needs a path and a layout")
	}
	if len(s.Rates) == 0 {
		return errors.New("no rates")
	}
	for i := range s.Rates {
		r := &s.Rates[i]
		src, tgt, ok := strings.Cut(r.Pair, "_")
		if !ok || src == tgt || !money.IsSupported(src) || !money.IsSupported(tgt) {
			return fmt.Errorf("pair %q is not like USD_ETB", r.Pair)
		}
		if len(r.Paths) == 0 || r.Per < 0 {
			return fmt.Errorf("%s needs a path, and per may not be negative", r.Pair)
		}
		if r.Per == 0 {
			r.Per = 1
		}
	}
	for _, values := range []map[string]string{s.Headers, s.Query} {
		for name, v := range values {
			var missing string
			values[name] = os.Expand(v, func(key string) string {
				value, ok := env(key)
				if !ok || value == "" {
					missing = key
				}
				return value
			})
			if missing != "" {
				return fmt.Errorf("%w: %s", errMissingKey, missing)
			}
		}
	}
	return nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
