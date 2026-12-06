// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"io"
	"sync"
	"unsafe"
)

import (
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/threading"
)

type HttpRequestBodyReader struct {
	S		IO.Stream
	_mu		sync.Mutex
}

func (t *HttpRequestBodyReader) Ctor() {}

func (t *HttpRequestBodyReader) Read(p []byte) (int, error) {
	return t.S.Read(p)
}

func (t *HttpRequestBodyReader) ReadAsync(p *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskF11(func(a *[]byte) error {
		r, err := io.ReadAll(t.S)
		*(*[]byte)(unsafe.Pointer(a)) = r
		return err
	}, cancellationToken, p)
}
func (t *HttpRequestBodyReader) ReadToEnd() ([]byte, error) {
	return io.ReadAll(t.S)
}
func (t *HttpRequestBodyReader) Seekable() bool {
	return false
}
func (t *HttpRequestBodyReader) Seek() {
	panic("EnableBodyBuffing not enabled, seek not allowed")
}

type HttpRequestBodyBuffer struct {
	_b			[]byte
	_buf		*bytes.Buffer
	_pos		int64
	_mu			sync.Mutex
}

func (t *HttpRequestBodyBuffer) Ctor() {}

func (t *HttpRequestBodyBuffer) Ctor_(s IO.Stream) {
	b, err := io.ReadAll(s)
	if err != nil {
		panic("buffing request body error: " + err.Error())
	}
	t._b = b
}

func (t *HttpRequestBodyBuffer) Read(p []byte) (int, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._buf == nil {
		t._buf = bytes.NewBuffer(t._b)
	}
	return t._buf.Read(p)
}

func (t *HttpRequestBodyBuffer) ReadAsync(p *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskF11(func(a *[]byte) error {
		r, err := io.ReadAll(t)
		*(*[]byte)(unsafe.Pointer(a)) = r
		return err
	}, cancellationToken, p)
}
func (t *HttpRequestBodyBuffer) ReadToEnd() ([]byte, error) {
	return io.ReadAll(t)
}
func (t *HttpRequestBodyBuffer) Seekable() bool {
	return true
}
func (t *HttpRequestBodyBuffer) Seek() {
	t._mu.Lock()
	defer t._mu.Unlock()
	t._buf = bytes.NewBuffer(t._b)
}
