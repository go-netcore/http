// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package http

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	std "net/http"
	"strconv"
	"strings"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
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

type contextRequestServicesProperty struct {
	references *features.FeatureReferences[featureInterfaces]
}

func (t *contextRequestServicesProperty) Get() core.IServiceProvider {
	feature := features.Fetch[featureInterfaces, features.IServiceProviderFeature, any](t.references, &t.references.Cache.ServiceProvider, nil, nil)
	if feature == nil {
		return nil
	}
	return feature.RequestServices().Get()
}

func (t *contextRequestServicesProperty) Set(provider core.IServiceProvider) {
	feature := features.Fetch[featureInterfaces, features.IServiceProviderFeature, any](t.references, &t.references.Cache.ServiceProvider, nil, nil)
	if feature == nil {
		panic("http feature [IServiceProviderFeature] is not available")
	}
	feature.RequestServices().Set(provider)
}

type contextRequestAbortedProperty struct {
	references *features.FeatureReferences[featureInterfaces]
}

func (t *contextRequestAbortedProperty) Get() *threading.CancellationToken {
	feature := features.Fetch[featureInterfaces, features.IHttpRequestLifetimeFeature, any](t.references, &t.references.Cache.Lifetime, nil, nil)
	if feature == nil {
		return nil
	}
	return feature.RequestAborted().Get()
}

func (t *contextRequestAbortedProperty) Set(token *threading.CancellationToken) {
	feature := features.Fetch[featureInterfaces, features.IHttpRequestLifetimeFeature, any](t.references, &t.references.Cache.Lifetime, nil, nil)
	if feature == nil {
		panic("http feature [IHttpRequestLifetimeFeature] is not available")
	}
	feature.RequestAborted().Set(token)
}

type contextSessionProperty struct {
	references *features.FeatureReferences[featureInterfaces]
}

func (t *contextSessionProperty) Get() session.ISession {
	feature := features.Fetch[featureInterfaces, session.ISessionFeature, any](t.references, &t.references.Cache.Session, nil, nil)
	if feature == nil {
		return nil
	}
	return feature.Session().Get()
}

func (t *contextSessionProperty) Set(current session.ISession) {
	feature := features.Fetch[featureInterfaces, session.ISessionFeature, any](t.references, &t.references.Cache.Session, nil, nil)
	if feature == nil {
		panic("http feature [ISessionFeature] is not available")
	}
	feature.Session().Set(current)
}

type contextUserProperty struct {
	references *features.FeatureReferences[featureInterfaces]
}

func (t *contextUserProperty) Get() *security.ClaimsPrincipal {
	feature := features.Fetch[featureInterfaces, features.IHttpAuthenticationFeature, any](t.references, &t.references.Cache.Auth, nil, nil)
	if feature != nil {
		return feature.User().Get()
	}
	principal := &security.ClaimsPrincipal{}
	principal.Ctor()
	return principal
}

func (t *contextUserProperty) Set(principal *security.ClaimsPrincipal) {
	feature := features.Fetch[featureInterfaces, features.IHttpAuthenticationFeature, any](t.references, &t.references.Cache.Auth, nil, nil)
	if feature == nil {
		panic("http feature [IHttpAuthenticationFeature] is not available")
	}
	feature.User().Set(principal)
}

type contextState struct {
	_collection features.IFeatureCollection
	_features   features.FeatureReferences[featureInterfaces]
	_request    internal.DefaultHttpRequest
	_response   internal.DefaultHttpResponse
	_connection internal.DefaultConnectionInfo
}

type DefaultHttpContext struct {
	_state *contextState

	_pRequestServices contextRequestServicesProperty
	_pRequestAborted  contextRequestAbortedProperty
	_pSession         contextSessionProperty
	_pUser            contextUserProperty
}

func (t *DefaultHttpContext) Ctor() {}

func (t *DefaultHttpContext) Ctor_(feature features.IFeatureCollection) {
	state := &contextState{_collection: feature}
	state._features.CtorCollection(feature)
	state._request.Ctor_(feature)
	state._response.Ctor_(feature, &state._request)
	state._connection.Ctor_(feature)
	t._state = state
	t.initProperties()
}

// initProperties 绑定 Context 层热属性到共享 FeatureReferences，确保路由和认证
// 包装按值复制 DefaultHttpContext 后仍共享同一 Feature 状态。
func (t *DefaultHttpContext) initProperties() {
	references := &t._state._features
	t._pRequestServices.references = references
	t._pRequestAborted.references = references
	t._pSession.references = references
	t._pUser.references = references
}

func (t *DefaultHttpContext) featureReferences() *features.FeatureReferences[featureInterfaces] {
	if t._state == nil {
		panic("http context features are not initialized")
	}
	return &t._state._features
}

func (t *DefaultHttpContext) Features() features.IFeatureCollection {
	if t._state == nil || t._state._collection == nil {
		panic("http context features are not initialized")
	}
	return t._state._collection
}

func (t *DefaultHttpContext) Request() http.IHttpRequest {
	if t._state == nil {
		return nil
	}
	return &t._state._request
}

func (t *DefaultHttpContext) Response() http.IHttpResponse {
	if t._state == nil {
		return nil
	}
	return &t._state._response
}

func (t *DefaultHttpContext) Connection() http.IHttpConnection {
	if t._state == nil {
		return nil
	}
	return &t._state._connection
}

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
	if t._pRequestServices.references == nil {
		panic("http context features are not initialized")
	}
	return &t._pRequestServices
}

func (t *DefaultHttpContext) RequestAborted() core.Property[*threading.CancellationToken] {
	if t._pRequestAborted.references == nil {
		panic("http context features are not initialized")
	}
	return &t._pRequestAborted
}

func (t *DefaultHttpContext) Session() core.Property[session.ISession] {
	if t._pSession.references == nil {
		panic("http context features are not initialized")
	}
	return &t._pSession
}

func (t *DefaultHttpContext) ItemsFeature() features.IItemFeature {
	references := t.featureReferences()
	return features.Fetch(references, &references.Cache.Items, t, func(context *DefaultHttpContext) features.IItemFeature {
		feature := &features.ItemFeature{}
		feature.Ctor()
		return feature
	})
}

func (t *DefaultHttpContext) lifetimeFeature() features.IHttpRequestLifetimeFeature {
	references := t.featureReferences()
	return features.Fetch[featureInterfaces, features.IHttpRequestLifetimeFeature, any](references, &references.Cache.Lifetime, nil, nil)
}

func (t *DefaultHttpContext) WebSocket() websockets.IWebSocketSupervisor {
	references := t.featureReferences()
	return features.Fetch(references, &references.Cache.Websocket, nil, func(state any) websockets.IWebSocketSupervisor {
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
	if t._pUser.references == nil {
		panic("http context features are not initialized")
	}
	return &t._pUser
}

func (t *DefaultHttpContext) ToStd() (*std.Request, http.IHttpStandardResponse) {
	responseFeature, ok := t.Features().Get(core.TypeOf[features.IHttpResponseFeature]()).(features.IHttpResponseFeature)
	if !ok || responseFeature == nil {
		panic("HTTP response feature is not available")
	}
	req := responseFeature.RequestFeature()
	if req == nil {
		panic("HTTP request feature is not available")
	}
	requestURL := req.Url().Get()
	if requestURL == nil {
		panic("HTTP request URL is not available")
	}
	urlCopy := *requestURL
	if urlCopy.Scheme == "" {
		urlCopy.Scheme = req.Scheme().Get()
	}
	if urlCopy.Host == "" {
		urlCopy.Host = req.Host().Get()
	}

	headerFeature := req.Headers().Get()
	headers := make(map[string][]string)
	transferEncoding := []string(nil)
	trailers := make(map[string][]string)
	if headerFeature != nil {
		headers = headerFeature.Store().Get()
		transferEncoding = append([]string(nil), headerFeature.TransferEncoding().Get()...)
		if trailer := headerFeature.Trailer().Get(); trailer != nil {
			trailers = trailer.Store().Get()
		}
		deleteHeaderFold(headers, header.Host)
		deleteHeaderFold(headers, header.TransferEncoding)
		if req.Chunked().Get() {
			declared := headerValuesFold(headers, header.Trailer)
			deleteHeaderFold(headers, header.Trailer)
			deleteHeaderFold(headers, header.ContentLength)
			trailers = declareStandardTrailers(trailers, declared)
		}
	}
	if headers == nil {
		headers = make(map[string][]string)
	}
	var body io.ReadCloser = std.NoBody
	if stream := req.Body().Get(); stream != nil {
		body = stream
		if headerFeature != nil {
			standardBody := &internal.StandardRequestBody{}
			standardBody.Ctor_(body, func() map[string][]string {
				trailer := headerFeature.Trailer().Get()
				if trailer == nil {
					return nil
				}
				return trailer.Store().Get()
			}, trailers)
			body = standardBody
		}
	}
	if trailers == nil {
		trailers = make(map[string][]string)
	}
	var contentLength int64
	if req.Chunked().Get() {
		contentLength = -1
		if len(transferEncoding) == 0 {
			transferEncoding = []string{"chunked"}
		}
	} else if headerFeature != nil {
		length, present, parseErr := headerFeature.ParseContentLength()
		if parseErr != nil {
			contentLength = -1
		} else if present {
			contentLength = length
		}
	}
	r := &std.Request{
		Method:           string(req.Method().Get()),
		URL:              &urlCopy,
		Proto:            req.Protocol().Get(),
		ProtoMinor:       req.ProtoMinor().Get(),
		ProtoMajor:       req.ProtoMajor().Get(),
		Header:           headers,
		Body:             body,
		ContentLength:    contentLength,
		TransferEncoding: append([]string(nil), transferEncoding...),
		Trailer:          trailers,
		Host:             req.Host().Get(),
		RemoteAddr:       remoteAddress(t),
		RequestURI:       urlCopy.RequestURI(),
		TLS:              standardTLS(t.Request(), t.Connection(), t.Features()),
	}
	r = r.WithContext(standardContext(t))
	hijackFeature, _ := req.Stream().Get().(features.IHttpHijackFeature)
	standardResponse := &internal.DefaultStandardResponse{}
	standardResponse.CtorInit(t.Response(), hijackFeature, func() error {
		stream := responseFeature.Body().Get()
		if stream == nil {
			return nil
		}
		return stream.Flush()
	})
	return r, standardResponse
}

func standardContext(ctx http.IHttpContext) context.Context {
	token := ctx.RequestAborted().Get()
	if token == nil {
		return context.Background()
	}
	result, cancel := context.WithCancel(context.Background())
	if token.IsCancel() {
		cancel()
		return result
	}
	token.Register(func([]any) { cancel() })
	return result
}

func standardTLS(req http.IHttpRequest, connection http.IHttpConnection, collection features.IFeatureCollection) *tls.ConnectionState {
	if req == nil || !req.IsHttps().Get() {
		return nil
	}
	if collection != nil {
		if feature, ok := collection.Get(core.TypeOf[features.IHttpsConnectionFeature]()).(features.IHttpsConnectionFeature); ok && feature != nil {
			state := feature.ConnectionState()
			return &state
		}
	}
	state := &tls.ConnectionState{HandshakeComplete: true}
	if connection == nil {
		return state
	}
	for _, certificate := range connection.ClientCertificates().Get() {
		leaf := certificate.Leaf
		if leaf == nil && len(certificate.Certificate) != 0 {
			leaf, _ = x509.ParseCertificate(certificate.Certificate[0])
		}
		if leaf != nil {
			state.PeerCertificates = append(state.PeerCertificates, leaf)
		}
	}
	return state
}

func deleteHeaderFold(headers map[string][]string, name string) {
	for key := range headers {
		if strings.EqualFold(key, name) {
			delete(headers, key)
		}
	}
}

func headerValuesFold(headers map[string][]string, name string) []string {
	var result []string
	for key, values := range headers {
		if strings.EqualFold(key, name) {
			result = append(result, values...)
		}
	}
	return result
}

func declareStandardTrailers(trailers map[string][]string, declarations []string) map[string][]string {
	result := make(map[string][]string, len(trailers))
	for key, values := range trailers {
		result[key] = append([]string(nil), values...)
	}
	for _, declaration := range declarations {
		for _, field := range strings.Split(declaration, ",") {
			key := std.CanonicalHeaderKey(strings.TrimSpace(field))
			if key == "" || isReservedTrailer(key) {
				continue
			}
			if _, ok := result[key]; !ok {
				result[key] = nil
			}
		}
	}
	return result
}

func isReservedTrailer(key string) bool {
	return strings.EqualFold(key, header.TransferEncoding) ||
		strings.EqualFold(key, header.Trailer) ||
		strings.EqualFold(key, header.ContentLength)
}

func remoteAddress(ctx http.IHttpContext) string {
	connection := ctx.Connection()
	if connection == nil {
		return ""
	}
	address := connection.RemoteIpAddress().Get()
	if address == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	port := connection.RemotePort().Get()
	if port <= 0 {
		return address
	}
	return net.JoinHostPort(address, strconv.Itoa(port))
}
