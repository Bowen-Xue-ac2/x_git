package hub

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCacheAndInvalidation(t *testing.T) {
	c := New("test")
	n := 0
	c.HTTP.Transport = fake(func(r *http.Request) (*http.Response, error) {
		if r.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer test" {
			t.Fatal("unexpected endpoint")
		}
		n++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	for _, method := range []string{"GET", "GET", "POST", "GET"} {
		var obj map[string]any
		if e := c.Do(t.Context(), method, "/test", nil, &obj); e != nil {
			t.Fatal(e)
		}
	}
	if n != 3 {
		t.Fatal(n)
	}
}
func TestUncertainWrites(t *testing.T) {
	c := New("test")
	n := 0
	c.HTTP.Transport = fake(func(r *http.Request) (*http.Response, error) { n++; return nil, context.DeadlineExceeded })
	e := c.Do(t.Context(), "POST", "/test", nil, nil)
	if n != 1 || e == nil || !strings.Contains(e.Error(), "uncertain") {
		t.Fatal(e)
	}
}
