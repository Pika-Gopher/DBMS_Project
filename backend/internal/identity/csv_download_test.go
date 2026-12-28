package identity

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCSVURLValidation(t *testing.T) {
	for _, tc := range []struct {
		url     string
		allowed bool
	}{
		{"https://res.cloudinary.com/example/raw/upload/data.csv", true},
		{"http://res.cloudinary.com/example", false},
		{"https://res.cloudinary.com.evil.test/data", false},
		{"https://res.cloudinary.com@127.0.0.1/data", false},
		{"https://res.cloudinary.com:8443/data", false},
		{"https://127.0.0.1/data", false},
	} {
		if got := validateCSVURL(tc.url) == nil; got != tc.allowed {
			t.Errorf("%s allowed=%v, want %v", tc.url, got, tc.allowed)
		}
	}
}

func TestDownloadCSVLimitsAndRedirects(t *testing.T) {
	for _, tc := range []struct {
		name      string
		response  *http.Response
		wantError bool
	}{
		{"success", &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("name\nTest\n"))}, false},
		{"http error", &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, true},
		{"too large", &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxCSVBytes+1)))}, true},
		{"redirect to internal", &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"http://127.0.0.1/"}}, Body: io.NopCloser(strings.NewReader(""))}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) { calls++; return tc.response, nil })
			_, err := downloadCSV("https://res.cloudinary.com/example/data.csv", transport)
			if (err != nil) != tc.wantError {
				t.Fatalf("error %v, want error %v", err, tc.wantError)
			}
			if tc.name == "redirect to internal" && calls != 1 {
				t.Fatalf("unsafe redirect was requested")
			}
		})
	}
}
