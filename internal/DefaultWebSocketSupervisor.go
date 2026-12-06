// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "sync"
import (
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/websockets"
	"github.com/go-netcore/core/threading"
)

type websocketFeature struct {
	_req features.IHttpRequestFeature
	_ws  features.IHttpWebSocketFeature
}

type DefaultWebSocketSupervisor struct {
	_ws   threading.TaskAny[websockets.IWebSocket]
	_refs *features.FeatureReferences[websocketFeature]
	_mu   sync.Mutex
	_c    bool
}

func (t *DefaultWebSocketSupervisor) Ctor() {
	t._refs = &features.FeatureReferences[websocketFeature]{}
}

func (t *DefaultWebSocketSupervisor) Ctor_(fs features.IFeatureCollection) {
	if fs == nil {
		panic("websocket feature collection cannot be nil")
	}
	t.Ctor()
	t._refs.CtorCollection(fs)
}

func (t *DefaultWebSocketSupervisor) request() features.IHttpRequestFeature {
	feature := features.Fetch[websocketFeature, features.IHttpRequestFeature, any](t._refs, &t._refs.Cache._req, nil, nil)
	if feature == nil {
		panic("http feature [IHttpRequestFeature] is not available")
	}
	return feature
}

func (t *DefaultWebSocketSupervisor) websocket() features.IHttpWebSocketFeature {
	return features.Fetch[websocketFeature, features.IHttpWebSocketFeature, any](t._refs, &t._refs.Cache._ws, nil, nil)
}

func (t *DefaultWebSocketSupervisor) Protocols() []string {
	return t.request().Headers().Get().WebSocketSubProtocols().Get() //Values(header.WebSocketSubProtocols)
}

func (t *DefaultWebSocketSupervisor) Options() websockets.Options {
	feature := t.websocket()
	if feature == nil {
		panic("http feature [IHttpWebSocketFeature] is not available")
	}
	return feature.Options()
}
func (t *DefaultWebSocketSupervisor) IsWebSocketRequest() bool {
	t._mu.Lock()
	defer t._mu.Unlock()
	return t.websocket() != nil && t._refs.Cache._ws.IsWebSocketRequest()
}
func (t *DefaultWebSocketSupervisor) AcceptWebSocketAsync() threading.TaskAny[websockets.IWebSocket] {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t.websocket() == nil {
		panic("http feature [IHttpWebSocketFeature] is not available; configure IApplicationBuilder.UseWebSockets(...)")
	}
	if t._c {
		return t._ws
	}
	t._c = true
	t._ws = t.websocket().AcceptAsync()
	return t._ws
}
