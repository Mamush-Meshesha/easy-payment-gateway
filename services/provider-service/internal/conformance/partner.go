package conformance

import (
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

type fault int

const (
	noFault     fault = iota
	noAnswer          // the money request arrives, then the connection breaks
	serverError       // the money request gets HTTP 503
	down              // nothing can be reached
)

// partner answers an adapter's requests on a local port with the case's
// exchanges. The adapter under test is the production code, unchanged.
type partner struct {
	url       string
	srv       *http.Server
	exchanges []exchange
	fault     fault
	fill      func(string) string

	mu       sync.Mutex
	calls    map[string]int
	money    []string // bodies of the money requests, in order
	problems []string
}

func startPartner(exchanges []exchange, f fault, fill func(string) string) (*partner, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &partner{url: "http://" + l.Addr().String(), exchanges: exchanges, fault: f, fill: fill, calls: map[string]int{}}
	if f == down {
		return p, l.Close()
	}
	p.srv = &http.Server{Handler: p}
	go func() { _ = p.srv.Serve(l) }()
	return p, nil
}

func (p *partner) close() {
	if p.srv != nil {
		_ = p.srv.Close()
	}
}

func (p *partner) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()

	// The nth request to a path gets its nth answer; the last one repeats.
	var ex *exchange
	n := p.calls[r.URL.Path]
	for i := range p.exchanges {
		if p.exchanges[i].Path == r.URL.Path {
			ex = &p.exchanges[i]
			if n == 0 {
				break
			}
			n--
		}
	}
	p.calls[r.URL.Path]++
	if ex == nil {
		p.problems = append(p.problems, "unexpected request to "+r.URL.Path)
		http.NotFound(w, r)
		return
	}
	for _, want := range ex.Expect {
		if want = p.fill(want); !strings.Contains(string(raw), want) {
			p.problems = append(p.problems, "the request to "+ex.Path+" does not contain "+want)
		}
	}
	status := ex.Status
	if ex.Money {
		p.money = append(p.money, string(raw))
		switch p.fault {
		case noAnswer:
			if c, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = c.Close()
			}
			return
		case serverError:
			http.Error(w, "", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
	}
	_, _ = io.WriteString(w, p.fill(string(ex.Body)))
}

func (p *partner) seen() (money, problems []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.money...), append([]string(nil), p.problems...)
}
