// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package http

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/session"
	"github.com/go-netcore/abs/security"
	"github.com/go-netcore/abs/websockets"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/http/internal"
)

type featureInterfaces struct {
	Items             features.IItemFeature
	ServiceProvider   features.IServiceProviderFeature
	Lifetime          features.IHttpRequestLifetimeFeature
	RequestIdentifier features.IHttpRequestIdentifierFeature
	Session           session.ISessionFeature
	Auth              features.IHttpAuthenticationFeature
	Websocket         websockets.IWebSocketSupervisor
}

type DefaultHttpContext struct {
	_features   *features.FeatureReferences[featureInterfaces]
	_request    http.IHttpRequest
	_response   http.IHttpResponse
	_connection http.IHttpConnection
}

func (t *DefaultHttpContext) Ctor() {}

func (t *DefaultHttpContext) Ctor_(feature features.IFeatureCollection) {
	t._features = &features.FeatureReferences[featureInterfaces]{}
	t._features.CtorCollection(feature)
	request := &internal.DefaultHttpRequest{}
	request.Ctor_(feature)
	t._request = request
	res := &internal.DefaultHttpResponse{}
	res.Ctor_(feature, request)
	t._response = res
	connection := &internal.DefaultConnectionInfo{}
	connection.Ctor_(feature)
	t._connection = connection
}

func (t *DefaultHttpContext) Features() features.IFeatureCollection {
	if t._features == nil {
		panic("http context features are not initialized")
	}
	return t._features.Collection()
}

func (t *DefaultHttpContext) Request() http.IHttpRequest { return t._request }

func (t *DefaultHttpContext) Response() http.IHttpResponse { return t._response }

func (t *DefaultHttpContext) Connection() http.IHttpConnection { return t._connection }

func (t *DefaultHttpContext) Items() map[any]any {
	return t.ItemsFeature().Items().Get()
}

// GetItem 从同步 Feature 中读取一个请求级数据。
func (t *DefaultHttpContext) GetItem(key any) (any, bool) {
	return t.ItemsFeature().GetItem(key)
}

// SetItem 向同步 Feature 写入一个请求级数据。
func (t *DefaultHttpContext) SetItem(key any, value any) {
	t.ItemsFeature().SetItem(key, value)
}

// RemoveItem 从同步 Feature 中删除一个请求级数据。
func (t *DefaultHttpContext) RemoveItem(key any) {
	t.ItemsFeature().RemoveItem(key)
}

func (t *DefaultHttpContext) RequestServices() core.Property[core.IServiceProvider] {
	f := features.Fetch[featureInterfaces, features.IServiceProviderFeature, any](t._features, &t._features.Cache.ServiceProvider, nil, nil)
	return core.PropertyFactory(func() core.IServiceProvider {
		if f == nil {
			return nil
		}
		return f.RequestServices().Get()
	}, func(s core.IServiceProvider) {
		if f == nil {
			panic("http feature [IServiceProviderFeature] is not available")
		}
		f.RequestServices().Set(s)
	})
}
func (t *DefaultHttpContext) RequestAborted() core.Property[*threading.CancellationToken] {
	return core.PropertyFactory(func() *threading.CancellationToken {
		feature := t.lifetimeFeature()
		if feature == nil {
			return nil
		}
		return feature.RequestAborted().Get()
	}, func(s *threading.CancellationToken) {
		feature := t.lifetimeFeature()
		if feature == nil {
			panic("http feature [IHttpRequestLifetimeFeature] is not available")
		}
		feature.RequestAborted().Set(s)
	})
}
func (t *DefaultHttpContext) Session() core.Property[session.ISession] {
	f := features.Fetch[featureInterfaces, session.ISessionFeature, any](t._features, &t._features.Cache.Session, nil, nil)
	return core.PropertyFactory(func() session.ISession {
		if f == nil {
			return nil
		}
		return f.Session().Get()
	}, func(s session.ISession) {
		if f == nil {
			panic("http feature [ISessionFeature] is not available")
		}
		f.Session().Set(s)
	})
}

func (t *DefaultHttpContext) ItemsFeature() features.IItemFeature {
	return features.Fetch(t._features, &t._features.Cache.Items, t, func(context *DefaultHttpContext) features.IItemFeature {
		feature := &features.ItemFeature{}
		feature.Ctor()
		return feature
	})
}

func (t *DefaultHttpContext) lifetimeFeature() features.IHttpRequestLifetimeFeature {
	return features.Fetch[featureInterfaces, features.IHttpRequestLifetimeFeature, any](t._features, &t._features.Cache.Lifetime, nil, nil)
}

func (t *DefaultHttpContext) requestIdentifierFeature() features.IHttpRequestIdentifierFeature {
	return features.Fetch[featureInterfaces, features.IHttpRequestIdentifierFeature, any](t._features, &t._features.Cache.RequestIdentifier, nil, nil)
}

func (t *DefaultHttpContext) WebSocket() websockets.IWebSocketSupervisor {
	return features.Fetch(t._features, &t._features.Cache.Websocket, nil, func(state any) websockets.IWebSocketSupervisor {
		supervisor := &internal.DefaultWebSocketSupervisor{}
		supervisor.Ctor_(t.Features())
		return supervisor
	})
}

func (t *DefaultHttpContext) Abort() {
	feature := t.lifetimeFeature()
	if feature == nil {
		panic("http feature [IHttpRequestLifetimeFeature] is not available")
	}
	feature.Abort()
}

func (t *DefaultHttpContext) User() core.Property[*security.ClaimsPrincipal] {
	return core.PropertyFactory(func() *security.ClaimsPrincipal {
		feature := features.Fetch[featureInterfaces, features.IHttpAuthenticationFeature, any](t._features, &t._features.Cache.Auth, nil, nil)
		if feature != nil {
			return feature.User().Get()
		}
		r := &security.ClaimsPrincipal{}
		r.Ctor()
		return r
	}, func(principal *security.ClaimsPrincipal) {
		feature := features.Fetch[featureInterfaces, features.IHttpAuthenticationFeature, any](t._features, &t._features.Cache.Auth, nil, nil)
		if feature != nil {
			feature.User().Set(principal)
		} else {
			panic("http feature [IHttpAuthenticationFeature] is not available")
		}
	})
}
