package internal

import (
	"io"
	"strings"
	"testing"
)

func TestStandardRequestBodySyncsTrailersAtEOF(t *testing.T) {
	current := map[string][]string{"X-Check": {"yes"}}
	calls := 0
	target := map[string][]string{}
	body := &StandardRequestBody{}
	body.Ctor_(io.NopCloser(strings.NewReader("hello")), func() map[string][]string {
		calls++
		return current
	}, target)

	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("body = %q, want hello", data)
	}
	if got := target["X-Check"]; len(got) != 1 || got[0] != "yes" {
		t.Fatalf("trailer = %v, want [yes]", got)
	}

	current["X-Check"][0] = "changed"
	if got := target["X-Check"][0]; got != "yes" {
		t.Fatalf("trailer alias changed to %q, want yes", got)
	}
	if err := body.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("trailer source calls = %d, want 1", calls)
	}
}

func TestStandardRequestBodySyncsTrailersOnClose(t *testing.T) {
	calls := 0
	target := map[string][]string{}
	body := &StandardRequestBody{}
	body.Ctor_(io.NopCloser(strings.NewReader("hello")), func() map[string][]string {
		calls++
		return map[string][]string{"X-Check": {"closed"}}
	}, target)

	if err := body.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := target["X-Check"]; len(got) != 1 || got[0] != "closed" {
		t.Fatalf("trailer = %v, want [closed]", got)
	}
	if calls != 1 {
		t.Fatalf("trailer source calls = %d, want 1", calls)
	}
}

func TestStandardRequestBodyAllowsMissingTrailerSource(t *testing.T) {
	body := &StandardRequestBody{}
	body.Ctor_(io.NopCloser(strings.NewReader("hello")), nil, nil)
	if _, err := io.ReadAll(body); err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if err := body.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
