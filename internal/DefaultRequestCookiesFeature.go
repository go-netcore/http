// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
)

type DefaultRequestCookieFeature struct {
	RC cookie.IRequestCookies
}

func (t *DefaultRequestCookieFeature) Ctor() {}

func (t *DefaultRequestCookieFeature) Ctor_(f features.IHttpRequestFeature) {
	if f == nil || f.Headers().Get() == nil {
		panic("http request feature is not available")
	}
	t.RC = &DefaultRequestCookie{
		S: make(map[string]string),
		B: make([]cookie.Builder, 0),
		R: f.Headers().Get().Cookie().Get(),
	}
}

func (t *DefaultRequestCookieFeature) Cookies() cookie.IRequestCookies {
	return t.RC
}
