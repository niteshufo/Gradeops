// GradeOps: a small stateless SGPA calculator used as the demo workload.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Set at build time with -ldflags "-X main.version=...".
var version = "dev"

var gradePoints = map[string]int{"O": 10, "A+": 9, "A": 8, "B+": 7, "B": 6, "C": 5, "P": 4, "F": 0}

type Course struct {
	Credits int    `json:"credits"`
	Grade   string `json:"grade"`
}

// SGPA returns the credit weighted grade point average, rounded to 2 places.
func SGPA(courses []Course) (float64, error) {
	if len(courses) == 0 {
		return 0, errors.New("at least one course is required")
	}
	var credits, points int
	for i, c := range courses {
		if c.Credits < 1 || c.Credits > 10 {
			return 0, fmt.Errorf("course %d: credits must be between 1 and 10", i+1)
		}
		p, ok := gradePoints[strings.ToUpper(c.Grade)]
		if !ok {
			return 0, fmt.Errorf("course %d: unknown grade %q", i+1, c.Grade)
		}
		credits += c.Credits
		points += c.Credits * p
	}
	return math.Round(float64(points)/float64(credits)*100) / 100, nil
}

type metrics struct {
	mu       sync.Mutex
	requests map[string]int // key: path|status
	buckets  []float64
	counts   []int
	sum      float64
	total    int
}

func newMetrics() *metrics {
	b := []float64{0.005, 0.025, 0.1, 0.5, 1}
	return &metrics{requests: map[string]int{}, buckets: b, counts: make([]int, len(b))}
}

func (m *metrics) observe(path string, status int, seconds float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[fmt.Sprintf("%s|%d", path, status)]++
	for i, b := range m.buckets {
		if seconds <= b {
			m.counts[i]++
		}
	}
	m.sum += seconds
	m.total++
}

// render writes the Prometheus text exposition format.
func (m *metrics) render(color string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var s strings.Builder
	fmt.Fprintf(&s, "# TYPE gradeops_build_info gauge\ngradeops_build_info{version=%q,color=%q} 1\n", version, color)
	s.WriteString("# TYPE gradeops_http_requests_total counter\n")
	keys := make([]string, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		path, status, _ := strings.Cut(k, "|")
		fmt.Fprintf(&s, "gradeops_http_requests_total{path=%q,status=%q} %d\n", path, status, m.requests[k])
	}
	s.WriteString("# TYPE gradeops_http_request_duration_seconds histogram\n")
	for i, b := range m.buckets {
		fmt.Fprintf(&s, "gradeops_http_request_duration_seconds_bucket{le=\"%g\"} %d\n", b, m.counts[i])
	}
	fmt.Fprintf(&s, "gradeops_http_request_duration_seconds_bucket{le=\"+Inf\"} %d\n", m.total)
	fmt.Fprintf(&s, "gradeops_http_request_duration_seconds_sum %g\n", m.sum)
	fmt.Fprintf(&s, "gradeops_http_request_duration_seconds_count %d\n", m.total)
	return s.String()
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// newHandler builds all routes. failReady simulates a broken release.
func newHandler(color string, failReady bool, logger *slog.Logger) http.Handler {
	m := newMetrics()
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"app": "gradeops", "version": version, "color": color})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if failReady {
			writeJSON(w, 503, map[string]string{"status": "not ready"})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprint(w, m.render(color))
	})
	mux.HandleFunc("POST /api/sgpa", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Courses []Course `json:"courses"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid JSON body"})
			return
		}
		result, err := SGPA(body.Courses)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]float64{"sgpa": result})
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		mux.ServeHTTP(rec, r)
		// Group unknown paths so that metric label count stays bounded.
		path := r.URL.Path
		switch path {
		case "/", "/healthz", "/readyz", "/metrics", "/api/sgpa":
		default:
			path = "other"
		}
		// Probes and scrapes are not user traffic.
		if path == "/healthz" || path == "/readyz" || path == "/metrics" {
			return
		}
		d := time.Since(start)
		m.observe(path, rec.status, d.Seconds())
		logger.Info("request", "method", r.Method, "path", path, "status", rec.status,
			"duration_ms", float64(d.Microseconds())/1000, "color", color, "version", version)
	})
}

// check is used by "gradeops check <url>" because the image has no shell or curl.
func check(url string) int {
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(url)
	if err != nil {
		fmt.Println("FAIL", err)
		return 1
	}
	defer res.Body.Close()
	fmt.Println(res.Status)
	if res.StatusCode != 200 {
		return 1
	}
	return 0
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "check" {
		os.Exit(check(os.Args[2]))
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           newHandler(env("COLOR", "local"), os.Getenv("FAIL_READY") == "true", logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		logger.Info("server started", "addr", srv.Addr, "version", version)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err.Error())
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	logger.Info("shutting down")
	timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(timeout)
}
