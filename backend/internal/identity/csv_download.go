package identity

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxCSVBytes = 5 << 20

// Both existing clients upload CSVs to Cloudinary and pass its secure URL.
func validateCSVURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" ||
		!strings.EqualFold(u.Hostname(), "res.cloudinary.com") || (u.Port() != "" && u.Port() != "443") {
		return fmt.Errorf("CSV URL must be an HTTPS Cloudinary resource")
	}
	return nil
}

func downloadCSV(raw string, transport http.RoundTripper) ([]byte, error) {
	if err := validateCSVURL(raw); err != nil {
		return nil, err
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many CSV redirects")
			}
			return validateCSVURL(req.URL.String())
		},
	}
	resp, err := client.Get(raw)
	if err != nil {
		return nil, fmt.Errorf("could not download CSV")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("CSV download returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxCSVBytes {
		return nil, fmt.Errorf("CSV exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCSVBytes+1))
	if err != nil {
		return nil, fmt.Errorf("could not read CSV")
	}
	if len(data) > maxCSVBytes {
		return nil, fmt.Errorf("CSV exceeds size limit")
	}
	return data, nil
}

// DownloadStudentCSV retrieves a bounded Cloudinary CSV for student onboarding.
func DownloadStudentCSV(raw string) ([]byte, error) { return downloadCSV(raw, nil) }
