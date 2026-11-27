package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSGPA(t *testing.T) {
	cases := []struct {
		name    string
		in      []Course
		want    float64
		wantErr bool
	}{
		{"weighted", []Course{{4, "O"}, {3, "A"}}, 9.14, false},
		{"lowercase grade", []Course{{3, "a+"}}, 9, false},
		{"fail grade counts credits", []Course{{4, "O"}, {4, "F"}}, 5, false},
		{"empty", nil, 0, true},
		{"zero credits", []Course{{0, "A"}}, 0, true},
		{"too many credits", []Course{{11, "A"}}, 0, true},
		{"unknown grade", []Course{{3, "Z"}}, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := SGPA(c.in)
			if (err != nil) != c.wantErr || got != c.want {
				t.Fatalf("got %v, %v; want %v, error=%v", got, err, c.want, c.wantErr)
			}
		})
	}
}

func serve(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func TestRoutes(t *testing.T) {
	h := newHandler("blue", false, quiet())
	cases := []struct {
		method, path, body string
		status             int
		contains           string
	}{
		{"GET", "/", "", 200, `"color":"blue"`},
		{"GET", "/healthz", "", 200, "ok"},
		{"GET", "/readyz", "", 200, "ready"},
		{"POST", "/api/sgpa", `{"courses":[{"credits":4,"grade":"O"}]}`, 200, `"sgpa":10`},
		{"POST", "/api/sgpa", `not json`, 400, "invalid JSON"},
		{"POST", "/api/sgpa", `{"courses":[]}`, 400, "at least one"},
		{"POST", "/api/sgpa", `{"x":"` + strings.Repeat("a", 20000) + `"}`, 400, "invalid JSON"},
		{"GET", "/api/sgpa", "", 405, ""},
		{"GET", "/nope", "", 404, ""},
	}
	for _, c := range cases {
		w := serve(h, c.method, c.path, c.body)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.contains) {
			t.Errorf("%s %s: got %d %q", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

func TestMetrics(t *testing.T) {
	h := newHandler("green", false, quiet())
	serve(h, "GET", "/", "")
	serve(h, "GET", "/random-1", "")
	serve(h, "GET", "/healthz", "")
	out := serve(h, "GET", "/metrics", "").Body.String()
	for _, want := range []string{
		`gradeops_http_requests_total{path="/",status="200"} 1`,
		`gradeops_http_requests_total{path="other",status="404"} 1`,
		`gradeops_http_request_duration_seconds_count 2`,
		`color="green"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics missing %q\n%s", want, out)
		}
	}
}

func TestFailReady(t *testing.T) {
	if w := serve(newHandler("green", true, quiet()), "GET", "/readyz", ""); w.Code != 503 {
		t.Fatalf("got %d, want 503", w.Code)
	}
}

func TestCheck(t *testing.T) {
	s := httptest.NewServer(newHandler("blue", false, quiet()))
	defer s.Close()
	if check(s.URL+"/healthz") != 0 {
		t.Fatal("healthy URL should return 0")
	}
	if check(s.URL+"/nope") != 1 {
		t.Fatal("404 should return 1")
	}
}
