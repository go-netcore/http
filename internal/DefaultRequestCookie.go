// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/collection/generic"
)

type DefaultRequestCookie struct {
	S		map[string]string
	B		[]cookie.Builder
	R		[]string
	L		bool
}

func (t *DefaultRequestCookie) Ctor() {
	t.S = make(map[string]string)
	t.B = make([]cookie.Builder, 0)
	t.R = make([]string, 0)
}

func (t *DefaultRequestCookie) Ctor_(h header.IHeader) {
	t.R = h.Cookie().Get()
}

func (t *DefaultRequestCookie) load() {
	if !t.L {
		s, b := cookie.Parse(t.R)
		t.S = s
		t.B = b
	}
}
func (t *DefaultRequestCookie) Store() map[string]string {
	t.load()
	return t.S
}

func (t *DefaultRequestCookie) Cookies() []cookie.Builder {
	t.load()
	return t.B
}
func (t *DefaultRequestCookie) Count() int {
	t.load()
	return len(t.S)
}
func (t *DefaultRequestCookie) Keys() collection.ICollection[generic.StringValue] {
	t.load()
	keys := &collection.List[generic.StringValue]{}
	for k, _ := range t.S {
		keys.Add(generic.StringValue(k))
	}
	return keys
}
func (t *DefaultRequestCookie) ContainsKey(key string) bool {
	t.load()
	_, ok := t.S[key]
	return ok
}
func (t *DefaultRequestCookie) TryGetValue(key string) (bool, string) {
	t.load()
	v, ok := t.S[key]
	return ok, v
}
