// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"io"
	"mime"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type requestFeatures struct {
	Request      features.IHttpRequestFeature
	Upgrade      features.IHttpUpgradeFeature
	Connection   features.IHttpConnectionFeature
	Cookie       features.IHttpRequestCookiesFeature
	QueryFeature map[string][]string
	FormFeature  threading.TaskAny[form.IFormValues]
}

type DefaultHttpRequest struct {
	_features *features.FeatureReferences[requestFeatures]
	_body     http.IBodyReader
	_bodyMu   sync.Mutex
}

func (t *DefaultHttpRequest) Ctor() {}

func (t *DefaultHttpRequest) Ctor_(feature features.IFeatureCollection) {
	t._features = &features.FeatureReferences[requestFeatures]{}
	t._features.CtorCollection(feature)
	features.Fetch[requestFeatures, features.IHttpConnectionFeature, any](t._features, &t._features.Cache.Connection, nil, nil)
}
func (t *DefaultHttpRequest) feature() features.IHttpRequestFeature {
	return features.Fetch[requestFeatures, features.IHttpRequestFeature, any](t._features, &t._features.Cache.Request, nil, nil)
}
func (t *DefaultHttpRequest) Timestamp() time.Time {
	return t.feature().Timestamp().Get()
}

func (t *DefaultHttpRequest) Url() core.Property[*url.URL] {
	return t.feature().Url()
}
func (t *DefaultHttpRequest) Method() core.Property[methods.HttpMethod] {
	return t.feature().Method()
}
func (t *DefaultHttpRequest) Scheme() core.Property[string] {
	return t.feature().Scheme()
}
func (t *DefaultHttpRequest) Host() core.Property[string] {
	return t.feature().Host()
}
func (t *DefaultHttpRequest) PathBase() core.Property[string] {
	return t.feature().PathBase()
}
func (t *DefaultHttpRequest) Path() core.Property[string] {
	return t.feature().Path()
}
func (t *DefaultHttpRequest) Query() core.Property[map[string][]string] {
	return t.feature().Query()
}
func (t *DefaultHttpRequest) QueryString() string {
	return t.feature().QueryString()
}
func (t *DefaultHttpRequest) Protocol() core.Property[string] {
	return t.feature().Protocol()
}
func (t *DefaultHttpRequest) Headers() header.IHeader {
	return t.feature().Headers().Get()
}
func (t *DefaultHttpRequest) ContentLength() core.Property[int64] {
	return core.PropertyFactory(func() int64 {
		return t.Headers().ContentLength()
	}, func(i int64) {
		t.Headers().Set(header.ContentLength, strconv.FormatInt(i, 10))
	})
}
func (t *DefaultHttpRequest) ContentType() core.Property[[]string] {
	return t.Headers().ContentType()
}
func (t *DefaultHttpRequest) Body() core.Property[http.IBodyReader] {
	return core.PropertyFactory(func() http.IBodyReader {
		t._bodyMu.Lock()
		defer t._bodyMu.Unlock()
		if t._body == nil {
			t._body = &HttpRequestBodyReader{S: t.feature().Body().Get()}
		}
		return t._body
	}, func(stream http.IBodyReader) {
		t._bodyMu.Lock()
		defer t._bodyMu.Unlock()
		t._body = stream
	})
}

func (t *DefaultHttpRequest) BodyReader() io.ReadCloser {
	return t.feature().Stream().Get()
}

func (t *DefaultHttpRequest) UserAgent() core.Property[[]string] {
	return t.Headers().UserAgent()
}

func (t *DefaultHttpRequest) ParseFormAsync(cancellationToken *threading.CancellationToken) threading.TaskAny[form.IFormValues] {
	if cancellationToken != nil && cancellationToken.IsCancel() {
		// 表单解析结果按请求缓存，不能绑定首个调用方的临时取消令牌；已取消的
		// 调用直接返回空结果且不建立缓存，后续有效调用仍可完成解析。
		return threading.FromResult[form.IFormValues](nil)
	}
	return features.Fetch(t._features, &t._features.Cache.FormFeature, t.feature(), func(state features.IHttpRequestFeature) threading.TaskAny[form.IFormValues] {
		return threading.RunTaskAny(func(states ...any) form.IFormValues {
			s := states[0].(features.IHttpRequestFeature)
			fv := &form.Values{}
			fv.Ctor_(s)
			fv.Parse()
			return fv
		}, cancellationToken, state)
	})
}

func (t *DefaultHttpRequest) Form() core.Property[form.IFormValues] {
	return core.PropertyFactory(func() form.IFormValues {
		if t._features.Cache.FormFeature == nil {
			panic("invoke 'ParseFormAsync' before access 'Form' property")
		}
		return t._features.Cache.FormFeature.Result()
	}, func(values form.IFormValues) {
		t._features.Cache.FormFeature = threading.FromResult(values)
	})
}
func (t *DefaultHttpRequest) HasFormContentType() bool {
	contentType, _, err := mime.ParseMediaType(t.Headers().Get(header.ContentType))
	if err != nil {
		contentType, _, _ = strings.Cut(t.Headers().Get(header.ContentType), ";")
		contentType = strings.TrimSpace(contentType)
	}
	switch strings.ToLower(contentType) {
	case "application/x-www-form-urlencoded", "multipart/form-data", "text/plain":
		return true
	default:
		return false
	}
}
func (t *DefaultHttpRequest) IsHttps() core.Property[bool] {
	return core.PropertyFactory(func() bool {
		return t.Scheme().Get() == "https"
	}, func(s bool) {
		if s {
			t.Scheme().Set("https")
		} else {
			t.Scheme().Set("http")
		}
	})
}
func (t *DefaultHttpRequest) Cookies() cookie.IRequestCookies {
	return features.Fetch(t._features, &t._features.Cache.Cookie, t, func(state *DefaultHttpRequest) features.IHttpRequestCookiesFeature {
		return &DefaultRequestCookieFeature{
			RC: &DefaultRequestCookie{
				S: make(map[string]string),
				B: make([]cookie.Builder, 0),
				R: state.Headers().Cookie().Get(),
				L: false,
			},
		}
	}).Cookies()
}
func (t *DefaultHttpRequest) IsUpgradeRequest() bool {
	features.Fetch[requestFeatures, features.IHttpUpgradeFeature, any](t._features, &t._features.Cache.Upgrade, nil, nil)
	return t._features.Cache.Upgrade != nil && t._features.Cache.Upgrade.IsUpgradableRequest()
}

func (t *DefaultHttpRequest) EnableBodyBuffing() {
	t._bodyMu.Lock()
	defer t._bodyMu.Unlock()
	switch t._body.(type) {
	case *HttpRequestBodyBuffer:
		//ignore
	default:
		body := &HttpRequestBodyBuffer{}
		body.Ctor_(t.feature().Body().Get())
		t._body = body
	}
}
