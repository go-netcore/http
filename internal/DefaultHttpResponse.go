// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"strconv"
	"strings"
	"sync/atomic"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/abs/http/status"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type responseInterface struct {
	Request    http.IHttpRequest
	Response   features.IHttpResponseFeature
	Body		features.IHttpResponseBodyFeature
	Cookies    features.IHttpResponseCookiesFeature
	BodyWriter http.IBodyWriter
}

type DefaultHttpResponse struct {
	_features	*features.FeatureReferences[responseInterface]
	_t			core.F11[*threading.CancellationToken, threading.Task]
	_m			core.F01[threading.Task]
	_r			http.IHttpRequest
	_s			atomic.Bool
}

func (t *DefaultHttpResponse) Ctor() {
	t._t = func(*threading.CancellationToken) threading.Task { return threading.CompletedTask() }
	t._m = func() threading.Task { return threading.CompletedTask() }
	t._s.Store(false)
}

func (t *DefaultHttpResponse) Ctor_(feature features.IFeatureCollection, req http.IHttpRequest) {
	t.Ctor()
	t._features = &features.FeatureReferences[responseInterface]{}
	t._features.CtorCollection(feature)
	t._r = req
}

func (t *DefaultHttpResponse) Request() http.IHttpRequest {
	return t._r
}

func (t *DefaultHttpResponse) HasStarted() bool {
	return features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](t._features, &t._features.Cache.Body, nil, nil).HasStarted()
}

func (t *DefaultHttpResponse) StatusCode() core.Property[int] {
	return features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil).StatusCode()
}

func (t *DefaultHttpResponse) Headers() header.IHeader {
	return features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil).Headers()
}

func (t *DefaultHttpResponse) WriteBody(p []byte) (int, error) {
	return features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](t._features, &t._features.Cache.Body, nil, nil).WriteBody(p)
}

func (t *DefaultHttpResponse) BodyWriter() http.IBodyWriter {
	return features.Fetch(t._features, &t._features.Cache.BodyWriter, t._features.Cache.Body, func(state features.IHttpResponseBodyFeature) http.IBodyWriter {
		return state.TakeWriter()
	})
}
func (t *DefaultHttpResponse) Cookies() cookie.IResponseCookies {
	response := features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil)
	return features.Fetch(t._features, &t._features.Cache.Cookies, response, func(state features.IHttpResponseFeature) features.IHttpResponseCookiesFeature {
		return core.New[*DefaultResponseCookieFeature](state)
	}).Cookies()
}
func (t *DefaultHttpResponse) Redirect(location string, permanent bool) {
	if permanent {
		features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil).StatusCode().Set(301)
	} else {
		features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil).StatusCode().Set(302)
	}
	t.Headers().Set(header.Location, location)
}
func (t *DefaultHttpResponse) ContentLength() core.Property[int64] {
	return core.PropertyFactory(func() int64 {
		cl := t.Headers().Get(header.ContentLength)
		if len(cl) > 0 {
			length, _ := strconv.Atoi(cl)
			return int64(length)
		}
		return 0
	}, func(i int64) {
		t.Headers().Set(header.ContentLength, strconv.FormatInt(i, 10))
	})
}
func (t *DefaultHttpResponse) ContentType() core.Property[string] {
	return core.PropertyFactory(func() string {
		return t.Headers().Get(header.ContentType)
	}, func(s string) {
		t.Headers().Set(header.ContentType, s)
	})
}

func (t *DefaultHttpResponse) WriteAsync(content, contentType, charset string, cancellationToken *threading.CancellationToken) threading.Task {
	if contentType != "" {
		t.Headers().Set(header.ContentType, strings.Join([]string{ contentType, charset }, ";charset="))
	}
	return t.StartAsync(cancellationToken).ContinueWith(func(states ...any) {
		_, err := t.WriteBody([]byte(content))
		if err != nil {
			panic("http write content error: " + err.Error())
		}
		t.CompleteAsync().Wait()
	})
}
func (t *DefaultHttpResponse) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	response := features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil)
	if _, ok := status.CodeDescription[response.StatusCode().Get()]; !ok {
		return threading.CompletedTask()
	}
	body := features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](t._features, &t._features.Cache.Body, nil, nil)
	return t._t(cancellationToken).ContinueWith(func(states ...any) {
		states[0].(features.IHttpResponseBodyFeature).StartAsync(cancellationToken).Wait()
	}, body)
}
func (t *DefaultHttpResponse) CompleteAsync() threading.Task {
	body := features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](t._features, &t._features.Cache.Body, nil, nil)
	return t._m().ContinueWith(func(states ...any) {
		states[0].(features.IHttpResponseBodyFeature).CompleteAsync().Wait()
	}, body)
}
func (t *DefaultHttpResponse) OnStarting(callback func(any) threading.Task, state any) {
	if t.HasStarted() {
		panic("invalid operate on [IHttpResponse.OnStarting]")
	}
	p := t._t
	t._t = func(cancellationToken *threading.CancellationToken) threading.Task {
		return callback(state).ContinueWith(func(states ...any) {
			states[0].(core.F11[*threading.CancellationToken, threading.Task])(cancellationToken).Wait()
		}, p)
	}
}
func (t *DefaultHttpResponse) OnCompleted(callback func(any) threading.Task, state any) {
	p := t._m
	t._m = func() threading.Task {
		return callback(state).ContinueWith(func(states ...any) {
			states[0].(core.F01[threading.Task])().Wait()
		}, p)
	}
}
