// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
)

type DefaultResponseCookieFeature struct {
	_cookies cookie.IResponseCookies
}

func (t *DefaultResponseCookieFeature) Ctor() {}

func (t *DefaultResponseCookieFeature) Ctor_(r features.IHttpResponseFeature) {
	if r == nil {
		panic("http response feature is not available")
	}
	cookies := &DefaultResponseCookie{}
	cookies.Ctor_(r.Headers())
	t._cookies = cookies
}

func (t *DefaultResponseCookieFeature) Cookies() cookie.IResponseCookies {
	if t._cookies == nil {
		panic("response cookie feature is not initialized")
	}
	return t._cookies
}
