// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
)

type DefaultRequestCookieFeature struct{
	RC		cookie.IRequestCookies
}

func (t *DefaultRequestCookieFeature) Ctor() {}

func (t *DefaultRequestCookieFeature) Ctor_(f features.IHttpRequestFeature) {
	t.RC = &DefaultRequestCookie{ make(map[string]string), make([]cookie.Builder, 0), f.Headers().Get().Cookie().Get(), false }
}

func (t *DefaultRequestCookieFeature) Cookies() cookie.IRequestCookies {
	return t.RC
}
