package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"payment-gateway/fx-service/internal/engine"
)

const (
	fetchTimeout = 15 * time.Second
	maxBody      = 2 << 20
)

// Recorder stores what a source says (the engine).
type Recorder interface {
	// LastObserved is the time of a source's newest rate; zero when it has none.
	LastObserved(source string) (time.Time, error)
	Record(src, tgt, rate, source, actor string, observedAt time.Time) (time.Time, error)
}

// Ingestor pulls every source at its own interval.
type Ingestor struct {
	sources []Source
	rates   Recorder
	client  *http.Client
	now     func() time.Time
}

func New(sources []Source, rates Recorder) *Ingestor {
	return &Ingestor{sources: sources, rates: rates, now: time.Now, client: &http.Client{
		Timeout: fetchTimeout,
		// The headers can hold a key: never take them to another host, or off TLS.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errors.New("redirect to another host refused")
			}
			return nil
		},
	}}
}

// wait is how long a source's last rates still hold. Some APIs count every call,
// so a restart must not cost one.
func (in *Ingestor) wait(s Source) time.Duration {
	last, err := in.rates.LastObserved(s.Name)
	if err != nil || last.IsZero() {
		return 0
	}
	return min(max(last.Add(time.Duration(s.Every)).Sub(in.now()), 0), time.Duration(s.Every))
}

// Start pulls each source when its last rates have aged by its interval, and
// then at that interval, until ctx ends.
func (in *Ingestor) Start(ctx context.Context) {
	for _, s := range in.sources {
		go func() {
			timer := time.NewTimer(in.wait(s))
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				// A source that fails keeps its last rate until that is too old to use.
				if err := in.Pull(ctx, s); err != nil {
					log.Printf("[FX] source %s: %v", s.Name, err)
				}
				timer.Reset(time.Duration(s.Every))
			}
		}()
	}
}

// Pull reads one source once. A pair that cannot be read does not stop the others.
func (in *Ingestor) Pull(ctx context.Context, s Source) error {
	doc, err := in.fetch(ctx, s)
	if err != nil {
		return err
	}
	observed := in.now()
	if s.ObservedAt != nil {
		if observed, err = s.ObservedAt.read(doc); err != nil {
			return fmt.Errorf("observedAt: %w", err)
		}
	}
	var failed []error
	for _, r := range s.Rates {
		rate, err := r.read(doc)
		if err == nil {
			src, tgt, _ := strings.Cut(r.Pair, "_")
			_, err = in.rates.Record(src, tgt, engine.RateString(rate), s.Name, "", observed)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", r.Pair, err))
		}
	}
	return errors.Join(failed...)
}

func (in *Ingestor) fetch(ctx context.Context, s Source) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range s.Headers {
		req.Header.Set(k, v)
	}
	if len(s.Query) > 0 {
		q := req.URL.Query()
		for k, v := range s.Query {
			q.Set(k, v)
		}
		req.URL.RawQuery = q.Encode()
	}
	res, err := in.client.Do(req)
	if err != nil {
		var withURL *url.Error // names the whole URL, and a key can be in it
		if errors.As(err, &withURL) {
			err = withURL.Err
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %d", res.StatusCode)
	}
	dec := json.NewDecoder(io.LimitReader(res.Body, maxBody))
	dec.UseNumber() // exact decimals, never float
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("answer is not JSON: %w", err)
	}
	return doc, nil
}

func (r RateField) read(doc any) (*big.Rat, error) {
	sum := new(big.Rat)
	for _, path := range r.Paths {
		v, err := number(doc, path)
		if err != nil {
			return nil, err
		}
		sum.Add(sum, v)
	}
	sum.Quo(sum, big.NewRat(int64(len(r.Paths)), 1)).Quo(sum, big.NewRat(r.Per, 1))
	if r.Over != "" {
		v, err := number(doc, r.Over)
		if err != nil {
			return nil, err
		}
		sum.Quo(sum, v)
	}
	if r.Inverse {
		sum.Inv(sum)
	}
	return sum, nil
}

// number is the positive number at a path.
func number(doc any, path string) (*big.Rat, error) {
	text, err := find(doc, path)
	if err != nil {
		return nil, err
	}
	v, ok := new(big.Rat).SetString(strings.ReplaceAll(text, ",", ""))
	if !ok || v.Sign() <= 0 {
		return nil, fmt.Errorf("%s is not a rate: %q", path, text)
	}
	return v, nil
}

func (t TimeField) read(doc any) (time.Time, error) {
	text, err := find(doc, t.Path)
	if err != nil {
		return time.Time{}, err
	}
	if t.Layout == "unix" {
		n, err := strconv.ParseInt(text, 10, 64)
		return time.Unix(n, 0), err
	}
	return time.Parse(t.Layout, text)
}

// find returns the text or number at a path like "rates.USD", "data[0].rate" or
// "data[code=USD].buying" (the first element whose code is USD).
func find(doc any, path string) (string, error) {
	missing := fmt.Errorf("nothing at %q", path)
	at := doc
	for _, part := range strings.Split(path, ".") {
		name, rest, hasIndex := strings.Cut(part, "[")
		if name != "" {
			obj, ok := at.(map[string]any)
			if !ok {
				return "", missing
			}
			at = obj[name]
		}
		if !hasIndex {
			continue
		}
		list, ok := at.([]any)
		if !ok {
			return "", missing
		}
		at = pick(list, strings.TrimSuffix(rest, "]"))
	}
	switch v := at.(type) {
	case string:
		return strings.TrimSpace(v), nil
	case json.Number:
		return v.String(), nil
	}
	return "", missing
}

func pick(list []any, index string) any {
	key, want, byKey := strings.Cut(index, "=")
	if !byKey {
		if i, err := strconv.Atoi(index); err == nil && i >= 0 && i < len(list) {
			return list[i]
		}
		return nil
	}
	for _, item := range list {
		if obj, ok := item.(map[string]any); ok && fmt.Sprint(obj[key]) == want {
			return item
		}
	}
	return nil
}
