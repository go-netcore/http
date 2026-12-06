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
	t._factory = factory
}

func (t *RequestServicesContainerMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	ctx.Features().Set(core.TypeOf[features.IServiceProviderFeature](), core.New[*RequestServicesFeature](t._factory.CreateScope().ServiceProvider()))
	return next(ctx)
}
