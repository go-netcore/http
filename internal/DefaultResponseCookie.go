// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"strings"
	"time"
)
import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/header"
)

type DefaultResponseCookie struct {
	_s []cookie.Builder
	_h header.IHeader
}

func (t *DefaultResponseCookie) Ctor() {
	t._s = make([]cookie.Builder, 0)
}
func (t *DefaultResponseCookie) Ctor_(h header.IHeader) {
	if h == nil {
		panic("response headers cannot be nil")
	}
	t.Ctor()
	t._h = h
}

func (t *DefaultResponseCookie) Append(key string, val string, isHttps bool) {
	t.ensureHeaders()
	builder := &cookie.Builder{}
	builder.Ctor_(key, val)
	v := builder.ToString(isHttps)
	if v != "" {
		t._h.Add(header.SetCookie, v)
	}
}
func (t *DefaultResponseCookie) AppendWithOptions(key string, val string, options cookie.Options, isHttps bool) {
	t.ensureHeaders()
	builder := &cookie.Builder{}
	builder.Name().Set(key)
	builder.Value().Set(val)
	builder.Path().Set(options.Path().Get())
	builder.Domain().Set(options.Domain().Get())
	builder.Expiration().Set(options.Expiration().Get())
	builder.MaxAge().Set(options.MaxAge().Get())
	builder.HttpOnly().Set(options.HttpOnly().Get())
	builder.SecurePolicy().Set(options.SecurePolicy().Get())
	if options.HasSameSiteMode() {
		builder.SameSiteMode().Set(options.SameSiteMode().Get())
	}
	v := builder.ToString(isHttps)
	if v != "" {
		t._h.Add(header.SetCookie, v)
	}
}

func (t *DefaultResponseCookie) Delete(key string, isHttps bool) {
	t.ensureHeaders()
	values := t._h.Values(header.SetCookie)
	kept := make([]string, 0, len(values))
	for _, value := range values {
		name, _, ok := strings.Cut(value, "=")
		if ok && strings.TrimSpace(name) == key {
			continue
		}
		kept = append(kept, value)
	}

	builder := &cookie.Builder{}
	builder.Name().Set(key)
	builder.Value().Set("")
	builder.Path().Set("/")
	builder.Expiration().Set(time.Unix(1, 0).UTC())
	builder.MaxAge().Set(-1)
	if value := builder.ToString(isHttps); value != "" {
		kept = append(kept, value)
	}
	if len(kept) == 0 {
		t._h.Del(header.SetCookie)
		return
	}
	t._h.SetCookie().Set(kept)
}

func (t *DefaultResponseCookie) ensureHeaders() {
	if t._h == nil {
		panic("response headers are not available")
	}
}
