// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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

type requestContentLengthProperty struct {
	request *DefaultHttpRequest
}

func (t *requestContentLengthProperty) Get() int64 {
	feature := t.request.feature()
	if feature.Chunked().Get() {
		return -1
	}
	headers := feature.Headers().Get()
	if headers == nil {
		return 0
	}
	length, _, err := headers.ParseContentLength()
	if err != nil {
		return 0
	}
	return length
}

func (t *requestContentLengthProperty) Set(i int64) {
	t.request.Headers().Set(header.ContentLength, strconv.FormatInt(i, 10))
}

type requestBodyProperty struct {
	request *DefaultHttpRequest
}

func (t *requestBodyProperty) Get() http.IBodyReader {
	request := t.request
	request._bodyMu.Lock()
	defer request._bodyMu.Unlock()
	if request._body == nil {
		request._body = &HttpRequestBodyReader{S: request.feature().Body().Get()}
	}
	return request._body
}

func (t *requestBodyProperty) Set(stream http.IBodyReader) {
	request := t.request
	request._bodyMu.Lock()
	defer request._bodyMu.Unlock()
	request._body = stream
}

type requestFormProperty struct {
	request *DefaultHttpRequest
}

func (t *requestFormProperty) Get() form.IFormValues {
	request := t.request
	if request._features.Cache.FormFeature == nil {
		panic("invoke 'ParseFormAsync' before access 'Form' property")
	}
	return request._features.Cache.FormFeature.Result()
}

func (t *requestFormProperty) Set(values form.IFormValues) {
	t.request._features.Cache.FormFeature = threading.FromResult(values)
}

type requestIsHttpsProperty struct {
	request *DefaultHttpRequest
}

func (t *requestIsHttpsProperty) Get() bool {
	return t.request.Scheme().Get() == "https"
}

func (t *requestIsHttpsProperty) Set(value bool) {
	if value {
		t.request.Scheme().Set("https")
	} else {
		t.request.Scheme().Set("http")
	}
}

type DefaultHttpRequest struct {
	_features       features.FeatureReferences[requestFeatures]
	_body           http.IBodyReader
	_bodyMu         sync.Mutex
	_pContentLength requestContentLengthProperty
	_pBody          requestBodyProperty
	_pForm          requestFormProperty
	_pIsHttps       requestIsHttpsProperty
}

func (t *DefaultHttpRequest) Ctor() {
	t._pContentLength.request = t
	t._pBody.request = t
	t._pForm.request = t
	t._pIsHttps.request = t
}

func (t *DefaultHttpRequest) Ctor_(feature features.IFeatureCollection) {
	t.Ctor()
	t._features.CtorCollection(feature)
	features.Fetch[requestFeatures, features.IHttpConnectionFeature, any](&t._features, &t._features.Cache.Connection, nil, nil)
}
func (t *DefaultHttpRequest) feature() features.IHttpRequestFeature {
	return features.Fetch[requestFeatures, features.IHttpRequestFeature, any](&t._features, &t._features.Cache.Request, nil, nil)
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
	return &t._pContentLength
}
func (t *DefaultHttpRequest) ContentType() core.Property[[]string] {
	return t.Headers().ContentType()
}
func (t *DefaultHttpRequest) Body() core.Property[http.IBodyReader] {
	return &t._pBody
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
	return features.Fetch(&t._features, &t._features.Cache.FormFeature, t.feature(), func(state features.IHttpRequestFeature) threading.TaskAny[form.IFormValues] {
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
	return &t._pForm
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
	return &t._pIsHttps
}
func (t *DefaultHttpRequest) Cookies() cookie.IRequestCookies {
	return features.Fetch(&t._features, &t._features.Cache.Cookie, t, func(state *DefaultHttpRequest) features.IHttpRequestCookiesFeature {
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
	features.Fetch[requestFeatures, features.IHttpUpgradeFeature, any](&t._features, &t._features.Cache.Upgrade, nil, nil)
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
