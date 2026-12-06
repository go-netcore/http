// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type RequestServicesContainerMiddleware struct {
	_factory core.IServiceScopeFactory
}

func (t *RequestServicesContainerMiddleware) Ctor() {}

func (t *RequestServicesContainerMiddleware) Ctor_(factory core.IServiceScopeFactory) {
	if factory == nil {
		panic("request service scope factory cannot be nil")
	}
	t._factory = factory
}

func (t *RequestServicesContainerMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	if ctx == nil {
		panic("http context cannot be nil")
	}
	if next == nil {
		panic("request service middleware next handler cannot be nil")
	}
	feature := &RequestServicesFeature{}
	feature.Ctor_(t._factory)
	ctx.Features().Set(core.TypeOf[features.IServiceProviderFeature](), feature)
	return threading.RunTaskWithError(func(states ...any) (result error) {
		defer func() {
			if err := feature.Close(); err != nil && result == nil {
				result = err
			}
		}()
		return responseTaskError(next(ctx))
	}, nil)
}
