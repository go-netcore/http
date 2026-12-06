// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
)

type DefaultResponseCookieFeature struct {
	_cookies		cookie.IResponseCookies
}


func (t *DefaultResponseCookieFeature) Ctor() {}

func (t *DefaultResponseCookieFeature) Ctor_(r features.IHttpResponseFeature) {
	t._cookies = core.New[*DefaultResponseCookie](r.Headers())
}

func (t *DefaultResponseCookieFeature) Cookies() cookie.IResponseCookies {
	return t._cookies
}