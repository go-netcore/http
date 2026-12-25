// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"bufio"
	"errors"
	"net"
	"sync"
	"sync/atomic"

	std "net/http"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
)

type DefaultStandardResponse struct {
	w                http.IHttpResponse
	s                features.IHttpHijackFeature
	_flush           func() error
	h                atomic.Bool
	_headers         sync.Mutex
	_header          std.Header
	_headerCommitted bool
	_statusWritten   bool
}

func (t *DefaultStandardResponse) Ctor() {}

func (t *DefaultStandardResponse) CtorInit(w http.IHttpResponse, s features.IHttpHijackFeature, flush func() error) {
	t.w = w
	t.s = s
	t._flush = flush
}

func (t *DefaultStandardResponse) Header() std.Header {
	if t.h.Load() {
		panic("cannot access headers of a hijacked connection")
	}
	t._headers.Lock()
	defer t._headers.Unlock()
	if t._header == nil {
		values := t.w.Headers().Store().Get()
		if values == nil {
			values = make(map[string][]string)
		}
		t._header = std.Header(values)
	}
	return t._header
}

func (t *DefaultStandardResponse) CommitHeaders() {
	t._headers.Lock()
	defer t._headers.Unlock()
	t.commitHeadersLocked()
}

func (t *DefaultStandardResponse) commitHeadersLocked() {
	if t._header == nil || t._headerCommitted {
		return
	}
	t.w.Headers().Store().Set(map[string][]string(t._header))
	t._headerCommitted = true
}

func (t *DefaultStandardResponse) Write(p []byte) (n int, err error) {
	if t.h.Load() {
		panic("cannot write hijacked stream")
	}
	if len(p) > 0 {
		t.ensureContentType(p)
	}
	t._headers.Lock()
	t._statusWritten = true
	t.commitHeadersLocked()
	t._headers.Unlock()
	if !t.w.HasStarted() {
		if err := responseTaskError(t.w.StartAsync(nil)); err != nil {
			return 0, err
		}
	}
	return t.w.WriteBody(p)
}

func (t *DefaultStandardResponse) ensureContentType(p []byte) {
	t._headers.Lock()
	defer t._headers.Unlock()
	if t._headerCommitted {
		return
	}
	if t._header == nil {
		values := t.w.Headers().Store().Get()
		if values == nil {
			values = make(map[string][]string)
		}
		t._header = std.Header(values)
	}
	if len(t._header.Values("Content-Type")) != 0 {
		return
	}
	t._header.Set("Content-Type", std.DetectContentType(p))
}

func (t *DefaultStandardResponse) WriteHeader(statusCode int) {
	if t.h.Load() {
		panic("cannot write headers to a hijacked connection")
	}
	if statusCode < 100 || statusCode > 999 {
		panic("invalid HTTP status code")
	}
	t._headers.Lock()
	defer t._headers.Unlock()
	if t._statusWritten || t.w.HasStarted() {
		return
	}
	t._statusWritten = true
	t.w.StatusCode().Set(statusCode)
	t.commitHeadersLocked()
}
func (t *DefaultStandardResponse) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if t.s == nil {
		return nil, nil, errors.New("HTTP hijacking is not supported")
	}
	if t.h.Swap(true) {
		return nil, nil, errors.New("hijacked already")
	}
	connection, readWriter, err := t.s.Hijack()
	if err != nil {
		t.h.Store(false)
	}
	return connection, readWriter, err
}

func (t *DefaultStandardResponse) FlushError() error {
	if t.h.Load() {
		return errors.New("cannot flush hijacked stream")
	}
	t._headers.Lock()
	t._statusWritten = true
	t.commitHeadersLocked()
	t._headers.Unlock()
	if err := responseTaskError(t.w.StartAsync(nil)); err != nil {
		return err
	}
	if t._flush == nil {
		return nil
	}
	return t._flush()
}

func (t *DefaultStandardResponse) Flush() {
	_ = t.FlushError()
}

func (t *DefaultStandardResponse) Loaded() bool {
	return t.h.Load()
}

var _ http.IHttpStandardResponse = (*DefaultStandardResponse)(nil)
var _ std.Flusher = (*DefaultStandardResponse)(nil)
