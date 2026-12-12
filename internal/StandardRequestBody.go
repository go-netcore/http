// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"io"
	"sync"
)

// StandardRequestBody synchronizes HTTP trailers into the standard-library
// request trailer map when the body reaches EOF or is closed.
type StandardRequestBody struct {
	_reader   io.ReadCloser
	_trailers func() map[string][]string
	_target   map[string][]string
	_once     sync.Once
}

func (t *StandardRequestBody) Ctor() {}

// Ctor_ wraps body so trailer fields become visible to the
// standard-library handler after the body has been consumed.
func (t *StandardRequestBody) Ctor_(body io.ReadCloser, trailers func() map[string][]string, target map[string][]string) {
	t._reader = body
	t._trailers = trailers
	t._target = target
}

func (t *StandardRequestBody) Read(p []byte) (int, error) {
	n, err := t._reader.Read(p)
	if err == io.EOF {
		t.syncTrailers()
	}
	return n, err
}

func (t *StandardRequestBody) Close() error {
	err := t._reader.Close()
	t.syncTrailers()
	return err
}

func (t *StandardRequestBody) syncTrailers() {
	if t._trailers == nil || t._target == nil {
		return
	}
	t._once.Do(func() {
		for key, values := range t._trailers() {
			t._target[key] = append([]string(nil), values...)
		}
	})
}
