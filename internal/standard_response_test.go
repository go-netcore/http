package internal

import (
	"bufio"
	"errors"
	"net"
	"testing"

	"github.com/go-netcore/abs/http/header"
)

func newTestStandardResponse(t *testing.T) (*DefaultStandardResponse, *DefaultHttpResponse, *fakeResponseBodyFeature) {
	t.Helper()
	response, body, _ := newTestResponse(t)
	standard := &DefaultStandardResponse{}
	standard.CtorInit(response, nil, nil)
	return standard, response, body
}

func TestStandardResponseStagesAndCommitsHeaders(t *testing.T) {
	standard, response, _ := newTestStandardResponse(t)

	standard.Header().Set("X-Standard-Test", "one")
	if got := response.Headers().Get("X-Standard-Test"); got != "" {
		t.Fatalf("header was committed before CommitHeaders: %q", got)
	}

	standard.CommitHeaders()
	standard.CommitHeaders()
	if got := response.Headers().Get("X-Standard-Test"); got != "one" {
		t.Fatalf("committed header = %q, want one", got)
	}
}

func TestStandardResponseWriteSniffsContentTypeAndStartsOnce(t *testing.T) {
	standard, response, body := newTestStandardResponse(t)

	if _, err := standard.Write([]byte("hello")); err != nil {
		t.Fatalf("first Write() error = %v", err)
	}
	if _, err := standard.Write([]byte(" world")); err != nil {
		t.Fatalf("second Write() error = %v", err)
	}

	if got := response.Headers().Get(header.ContentType); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/plain; charset=utf-8", got)
	}
	if got := body.Body(); got != "hello world" {
		t.Fatalf("body = %q, want hello world", got)
	}
	started, completed := body.Counts()
	if started != 1 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 1/0", started, completed)
	}
}

func TestStandardResponsePreservesExplicitContentType(t *testing.T) {
	standard, response, _ := newTestStandardResponse(t)
	standard.Header().Set(header.ContentType, "application/json")

	if _, err := standard.Write([]byte("{}")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got := response.Headers().Get(header.ContentType); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
}

func TestStandardResponseWriteHeaderCommitsStatusAndHeaders(t *testing.T) {
	standard, response, body := newTestStandardResponse(t)
	standard.Header().Set("X-Standard-Test", "created")

	standard.WriteHeader(201)

	if got := response.StatusCode().Get(); got != 201 {
		t.Fatalf("status = %d, want 201", got)
	}
	if got := response.Headers().Get("X-Standard-Test"); got != "created" {
		t.Fatalf("header = %q, want created", got)
	}
	started, _ := body.Counts()
	if started != 0 {
		t.Fatalf("WriteHeader started the body %d times, want 0", started)
	}
}

func TestStandardResponseFirstWriteHeaderWins(t *testing.T) {
	standard, response, _ := newTestStandardResponse(t)

	standard.WriteHeader(201)
	standard.WriteHeader(202)

	if got := response.StatusCode().Get(); got != 201 {
		t.Fatalf("status = %d after second WriteHeader, want 201", got)
	}
}

func TestStandardResponseWriteHeaderAfterWriteIsIgnored(t *testing.T) {
	standard, response, _ := newTestStandardResponse(t)

	if _, err := standard.Write([]byte("hello")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	standard.WriteHeader(202)

	if got := response.StatusCode().Get(); got != 200 {
		t.Fatalf("status = %d after implicit Write status, want 200", got)
	}
}

func TestStandardResponseWriteReturnsStartFailure(t *testing.T) {
	standard, _, body := newTestStandardResponse(t)
	expected := errors.New("start failed")
	body.startErr = expected

	n, err := standard.Write([]byte("hello"))
	if n != 0 {
		t.Fatalf("Write() bytes = %d, want 0", n)
	}
	if !errors.Is(err, expected) {
		t.Fatalf("Write() error = %v, want %v", err, expected)
	}
	if got := body.Body(); got != "" {
		t.Fatalf("body = %q after start failure, want empty", got)
	}
	started, completed := body.Counts()
	if started != 0 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 0/0", started, completed)
	}
}

func TestStandardResponseFlushCommitsAndFlushes(t *testing.T) {
	response, body, _ := newTestResponse(t)
	flushCalls := 0
	standard := &DefaultStandardResponse{}
	standard.CtorInit(response, nil, func() error {
		flushCalls++
		return nil
	})
	standard.Header().Set("X-Standard-Test", "flushed")

	standard.Flush()

	if got := response.Headers().Get("X-Standard-Test"); got != "flushed" {
		t.Fatalf("flushed header = %q, want flushed", got)
	}
	started, _ := body.Counts()
	if started != 1 || flushCalls != 1 {
		t.Fatalf("started/flush calls = %d/%d, want 1/1", started, flushCalls)
	}
}

func TestStandardResponseFlushErrorPropagatesFailures(t *testing.T) {
	response, _, _ := newTestResponse(t)
	expected := errors.New("flush failed")
	standard := &DefaultStandardResponse{}
	standard.CtorInit(response, nil, func() error { return expected })

	if err := standard.FlushError(); !errors.Is(err, expected) {
		t.Fatalf("FlushError() = %v, want %v", err, expected)
	}
}

func TestStandardResponseFlushErrorReturnsStartFailure(t *testing.T) {
	standard, _, body := newTestStandardResponse(t)
	expected := errors.New("start failed")
	body.startErr = expected
	flushCalls := 0
	standard._flush = func() error {
		flushCalls++
		return nil
	}

	if err := standard.FlushError(); !errors.Is(err, expected) {
		t.Fatalf("FlushError() = %v, want %v", err, expected)
	}
	if flushCalls != 0 {
		t.Fatalf("flush calls = %d after start failure, want 0", flushCalls)
	}
}

type fakeStandardHijackFeature struct {
	connection net.Conn
	readWriter *bufio.ReadWriter
	err        error
	calls      int
}

func (t *fakeStandardHijackFeature) Abort() {}

func (t *fakeStandardHijackFeature) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	t.calls++
	return t.connection, t.readWriter, t.err
}

func TestStandardResponseHijackOwnsConnection(t *testing.T) {
	response, _, _ := newTestResponse(t)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	readWriter := bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server))
	hijack := &fakeStandardHijackFeature{connection: server, readWriter: readWriter}
	standard := &DefaultStandardResponse{}
	standard.CtorInit(response, hijack, nil)

	connection, gotReadWriter, err := standard.Hijack()
	if err != nil {
		t.Fatalf("Hijack() error = %v", err)
	}
	if connection != server || gotReadWriter != readWriter {
		t.Fatal("Hijack() did not return the host connection")
	}
	if !standard.Loaded() {
		t.Fatal("Loaded() = false after successful hijack")
	}
	if _, _, err := standard.Hijack(); err == nil {
		t.Fatal("second Hijack() succeeded, want an error")
	}
}

func TestStandardResponseHijackFailureKeepsResponseWritable(t *testing.T) {
	response, _, _ := newTestResponse(t)
	expected := errors.New("hijack failed")
	hijack := &fakeStandardHijackFeature{err: expected}
	standard := &DefaultStandardResponse{}
	standard.CtorInit(response, hijack, nil)

	if _, _, err := standard.Hijack(); !errors.Is(err, expected) {
		t.Fatalf("Hijack() error = %v, want %v", err, expected)
	}
	if standard.Loaded() {
		t.Fatal("Loaded() = true after failed hijack")
	}
}

func TestStandardResponseHijackUnsupported(t *testing.T) {
	standard, _, _ := newTestStandardResponse(t)
	if _, _, err := standard.Hijack(); err == nil {
		t.Fatal("Hijack() succeeded without an IHttpHijackFeature")
	}
	if standard.Loaded() {
		t.Fatal("Loaded() = true after unsupported hijack")
	}
}
