// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/collection/generic"
)

type DefaultRequestCookie struct {
	_mu sync.Mutex
	S   map[string]string
	B   []cookie.Builder
	R   []string
	L   bool
}

func (t *DefaultRequestCookie) Ctor() {
	t.S = make(map[string]string)
	t.B = make([]cookie.Builder, 0)
	t.R = make([]string, 0)
}

func (t *DefaultRequestCookie) Ctor_(h header.IHeader) {
	if h == nil {
		panic("request headers cannot be nil")
	}
	t.Ctor()
	t.R = h.Cookie().Get()
}

func (t *DefaultRequestCookie) load() {
	if !t.L {
		s, b := cookie.Parse(t.R)
		t.S = s
		t.B = b
		t.L = true
	}
}
func (t *DefaultRequestCookie) Store() map[string]string {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	result := make(map[string]string, len(t.S))
	for key, value := range t.S {
		result[key] = value
	}
	return result
}

func (t *DefaultRequestCookie) Cookies() []cookie.Builder {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	return append([]cookie.Builder(nil), t.B...)
}
func (t *DefaultRequestCookie) Count() int {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	return len(t.S)
}
func (t *DefaultRequestCookie) Keys() collection.ICollection[generic.StringValue] {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	keys := &collection.List[generic.StringValue]{}
	for k, _ := range t.S {
		keys.Add(generic.StringValue(k))
	}
	return keys
}
func (t *DefaultRequestCookie) ContainsKey(key string) bool {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	_, ok := t.S[key]
	return ok
}
func (t *DefaultRequestCookie) TryGetValue(key string) (bool, string) {
	t._mu.Lock()
	defer t._mu.Unlock()
	t.load()
	v, ok := t.S[key]
	return ok, v
}
