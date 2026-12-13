package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type recorder map[string]string

func (r recorder) Record(src, tgt, rate, source, actor string, at time.Time) (time.Time, error) {
	r[src+"_"+tgt] = fmt.Sprintf("%s %s %s", rate, source, at.UTC().Format(time.RFC3339))
	return at, nil
}

func (r recorder) LastObserved(string) (time.Time, error) { return time.Time{}, nil }

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestExampleFileIsValid(t *testing.T) {
	raw, err := os.ReadFile("../../rate-sources.example.json")
	require.NoError(t, err)
	s, err := Parse(raw, env(nil))
	require.NoError(t, err)
	require.Len(t, s, 1, "a source without its key is off")
	require.Equal(t, "central-bank", s[0].Name)
	s, err = Parse(raw, env(map[string]string{"FX_AGGREGATOR_KEY": "k"}))
	require.NoError(t, err)
	require.Equal(t, "Bearer k", s[1].Headers["Authorization"])
	none, err := Load("")
	require.NoError(t, err)
	require.Empty(t, none)
}

// The file that is deployed: two sources for the currencies of the country registry, in USD.
func TestDeployedSources(t *testing.T) {
	raw, err := os.ReadFile("../../rate-sources.json")
	require.NoError(t, err)
	sources, err := Parse(raw, env(map[string]string{"FASTFOREX_API_KEY": "k", "EXCHANGE_RATE_API_KEY": "k"}))
	require.NoError(t, err)
	require.Len(t, sources, 2)
	given := map[string]int{"USD": 2, "ZWG": 1} // exchangeratesapi does not have ZWG: it is refused until a source does
	for _, s := range sources {
		require.NotContains(t, s.URL, "key", "a key in the URL would be logged")
		for _, r := range s.Rates {
			require.Equal(t, "USD_", r.Pair[:4])
			given[r.Pair[4:]]++
		}
	}
	var countries []struct{ Currencies []string }
	raw, err = os.ReadFile("../../../routing-service/internal/engine/countries.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &countries))
	for _, c := range countries {
		for _, cur := range c.Currencies {
			require.Equal(t, 2, given[cur], cur)
		}
	}
}

// A key in the query is sent, and never shows in an error.
func TestPull_QueryKeyAndAnotherBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("access_key") != "secret" {
			http.Error(w, "{}", 401)
			return
		}
		fmt.Fprint(w, `{"at":1,"rates":{"USD":1.25,"ETB":200}}`)
	}))
	s, err := Parse([]byte(`[{"name":"x","url":"`+srv.URL+`","every":"1m","query":{"access_key":"${K}"},"observedAt":{"path":"at","layout":"unix"},"rates":[{"pair":"USD_ETB","paths":["rates.ETB"],"over":"rates.USD"}]}]`), env(map[string]string{"K": "secret"}))
	require.NoError(t, err)
	got := recorder{}
	require.NoError(t, New(s, got).Pull(context.Background(), s[0]))
	require.Equal(t, "160 x 1970-01-01T00:00:01Z", got["USD_ETB"])
	srv.Close()
	err = New(s, got).Pull(context.Background(), s[0])
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret")
}

func TestWait_ARestartCostsNoCall(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	for last, want := range map[time.Time]time.Duration{
		{}: 0, now.Add(-9 * time.Hour): 0, now.Add(-time.Hour): 7 * time.Hour, now.Add(time.Minute): 8 * time.Hour,
	} {
		in := New(nil, lastAt(last))
		in.now = func() time.Time { return now }
		require.Equal(t, want, in.wait(Source{Every: Duration(8 * time.Hour)}), last.String())
	}
}

type lastAt time.Time

func (l lastAt) LastObserved(string) (time.Time, error) { return time.Time(l), nil }
func (l lastAt) Record(string, string, string, string, string, time.Time) (time.Time, error) {
	return time.Time{}, nil
}

func TestPull(t *testing.T) {
	key := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("X-Key")
		fmt.Fprint(w, `{"data":[{"date":"2026-12-11"},{"code":"USD","buying":"1,240.10","selling":1240.3},{"code":"JPY","mid":85.5}],"rates":{"KES":128}}`)
	}))
	defer srv.Close()
	sources, err := Parse([]byte(`[{"name":"Bank","url":"`+srv.URL+`","every":"1h","headers":{"X-Key":"${K}"},"observedAt":{"path":"data[0].date","layout":"2006-01-02"},"rates":[
		{"pair":"USD_ETB","paths":["data[code=USD].buying","data[code=USD].selling"]},
		{"pair":"EUR_ETB","paths":["data[code=EUR].buying"]},
		{"pair":"JPY_ETB","paths":["data[code=JPY].mid"],"per":100},
		{"pair":"KES_USD","paths":["rates.KES"],"inverse":true}]}]`), env(map[string]string{"K": "secret"}))
	require.NoError(t, err)
	got := recorder{}
	err = New(sources, got).Pull(context.Background(), sources[0])
	require.ErrorContains(t, err, "EUR_ETB", "the missing pair is reported")
	require.Equal(t, "secret", key)
	const day = " bank 2026-12-11T00:00:00Z"
	require.Equal(t, recorder{"USD_ETB": "1240.2" + day, "JPY_ETB": "0.855" + day, "KES_USD": "0.0078125" + day}, got)
}

func TestPull_StoresNothingItCannotTrust(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"r":1,"at":1}`) }))
	defer other.Close()
	for name, answer := range map[string]http.HandlerFunc{
		"error status":      func(w http.ResponseWriter, _ *http.Request) { http.Error(w, `{"r":1,"at":1}`, 503) },
		"not JSON":          func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") },
		"zero rate":         func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"r":0,"at":1}`) },
		"no time":           func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"r":1}`) },
		"another host":      func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 302) },
		"rate is an object": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"r":{},"at":1}`) },
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(answer)
			defer srv.Close()
			s, err := Parse([]byte(`[{"name":"x","url":"`+srv.URL+`","every":"1m","observedAt":{"path":"at","layout":"unix"},"rates":[{"pair":"USD_ETB","paths":["r"]}]}]`), env(nil))
			require.NoError(t, err)
			got := recorder{}
			require.Error(t, New(s, got).Pull(context.Background(), s[0]))
			require.Empty(t, got)
		})
	}
}

func TestParse_Refuses(t *testing.T) {
	ok := `{"name":"x","url":"https://a.example","every":"1h","undated":true,"rates":[{"pair":"USD_ETB","paths":["r"]}]}`
	_, err := Parse([]byte("["+ok+"]"), env(nil))
	require.NoError(t, err)
	for name, change := range map[string][2]string{
		"plain http":      {"https://", "http://"},
		"too often":       {"1h", "5s"},
		"undeclared time": {`"undated":true,`, ""},
		"unknown pair":    {"USD_ETB", "USD_ZZZ"},
		"no path":         {`["r"]`, "[]"},
		"misspelt field":  {`"every"`, `"evry"`},
	} {
		_, err := Parse([]byte("["+strings.Replace(ok, change[0], change[1], 1)+"]"), env(nil))
		require.Error(t, err, name)
	}
	_, err = Parse([]byte("["+ok+","+ok+"]"), env(nil))
	require.Error(t, err, "two sources with one name")
}
