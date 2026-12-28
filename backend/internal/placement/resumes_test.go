package placement

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResumeArchive(t *testing.T) {
	id := primitive.NewObjectID()
	transport := transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("pdf data"))}, nil
	})
	data, err := ResumeArchive(context.Background(), []ResumeEntry{{ID: id, URL: "https://res.cloudinary.com/example/test.pdf"}}, transport)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != 1 || reader.File[0].Name != "resume-"+id.Hex()+".pdf" {
		t.Fatalf("unexpected archive entries: %v", reader.File)
	}
	file, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil || string(content) != "pdf data" {
		t.Fatalf("unexpected archive content: %q %v", content, err)
	}
}

func TestResumeArchiveRejectsUnsafeRedirect(t *testing.T) {
	calls := 0
	transport := transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"http://127.0.0.1/private"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	_, err := ResumeArchive(context.Background(), []ResumeEntry{{ID: primitive.NewObjectID(), URL: "https://res.cloudinary.com/example/test.pdf"}}, transport)
	if err == nil || calls != 1 {
		t.Fatalf("unsafe redirect was not blocked: calls=%d error=%v", calls, err)
	}
}
