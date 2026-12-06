// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "net/textproto"
import (
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core"
)

type DefaultResponseCookie struct {
	_s			[]cookie.Builder
	_h			header.IHeader
}

func (t *DefaultResponseCookie) Ctor() {
	t._s = make([]cookie.Builder, 0)
}
func (t *DefaultResponseCookie) Ctor_(h header.IHeader) {
	t.Ctor()
	t._h = h
}

func (t *DefaultResponseCookie) Append(key string, val string) {
	v := core.New[*cookie.Builder](key, val).ToString()
	if v != "" {
		textproto.MIMEHeader(t._h.Store().Get()).Add(header.SetCookie, v)
	}
}
func (t *DefaultResponseCookie) AppendWithOptions(key string, val string, options cookie.Options) {
	cookie := &cookie.Builder{}
	cookie.Name().Set(key)
	cookie.Value().Set(val)
	cookie.Path().Set(options.Path().Get())
	cookie.Domain().Set(options.Domain().Get())
	cookie.Expiration().Set(options.Expiration().Get())
	cookie.MaxAge().Set(options.MaxAge().Get())
	cookie.Secure().Set(options.Secure().Get())
	cookie.HttpOnly().Set(options.HttpOnly().Get())
	cookie.SameSiteMode().Set(options.SameSiteMode().Get())
	v := cookie.ToString()
	if v != "" {
		textproto.MIMEHeader(t._h.Store().Get()).Add(header.SetCookie, v)
	}
}

func (t *DefaultResponseCookie) Delete(key string) {
	textproto.MIMEHeader(t._h.Store().Get()).Del(key)
}