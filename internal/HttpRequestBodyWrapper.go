// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"errors"
	"io"
	"sync"
)

import (
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/threading"
)

type HttpRequestBodyReader struct {
	S   IO.Stream
	_mu sync.Mutex
}

func (t *HttpRequestBodyReader) Ctor() {}

func (t *HttpRequestBodyReader) Read(p []byte) (int, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t.S == nil {
		return 0, errors.New("request body stream is nil")
	}
	return t.S.Read(p)
}

func (t *HttpRequestBodyReader) ReadAsync(p *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskAny(func(states ...any) error {
		a := states[0].(*[]byte)
		if a == nil {
			return errors.New("request body read destination cannot be nil")
		}
		r, err := t.readAll()
		*a = r
		return err
	}, cancellationToken, p)
}
func (t *HttpRequestBodyReader) ReadToEnd() ([]byte, error) {
	return t.readAll()
}
func (t *HttpRequestBodyReader) Seekable() bool {
	return false
}
func (t *HttpRequestBodyReader) Seek() {
	panic("EnableBodyBuffing not enabled, seek not allowed")
}

func (t *HttpRequestBodyReader) readAll() ([]byte, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t.S == nil {
		return nil, errors.New("request body stream is nil")
	}
	return io.ReadAll(t.S)
}

type HttpRequestBodyBuffer struct {
	_b   []byte
	_buf *bytes.Buffer
	_err error
	_mu  sync.Mutex
}

func (t *HttpRequestBodyBuffer) Ctor() {}

func (t *HttpRequestBodyBuffer) Ctor_(s IO.Stream) {
	if s == nil {
		panic("buffing request body error: stream is nil")
	}
	b, err := io.ReadAll(s)
	t._b = b
	t._err = err
}

func (t *HttpRequestBodyBuffer) Read(p []byte) (int, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._err != nil {
		return 0, t._err
	}
	t.ensureBuffer()
	return t._buf.Read(p)
}

func (t *HttpRequestBodyBuffer) ReadAsync(p *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskAny(func(states ...any) error {
		a := states[0].(*[]byte)
		if a == nil {
			return errors.New("request body read destination cannot be nil")
		}
		t._mu.Lock()
		defer t._mu.Unlock()
		if t._err != nil {
			return t._err
		}
		t.ensureBuffer()
		r, err := io.ReadAll(t._buf)
		*a = r
		return err
	}, cancellationToken, p)
}
func (t *HttpRequestBodyBuffer) ReadToEnd() ([]byte, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._err != nil {
		return nil, t._err
	}
	t.ensureBuffer()
	return io.ReadAll(t._buf)
}
func (t *HttpRequestBodyBuffer) Seekable() bool {
	return true
}
func (t *HttpRequestBodyBuffer) Seek() {
	t._mu.Lock()
	defer t._mu.Unlock()
	t._buf = bytes.NewBuffer(t._b)
}

func (t *HttpRequestBodyBuffer) ensureBuffer() {
	if t._buf == nil {
		t._buf = bytes.NewBuffer(t._b)
	}
}
