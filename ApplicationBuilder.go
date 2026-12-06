// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package http

//***************************************************************************
//* ApplicationBuilder
//*
//* Create by 18lii 2023-1-19
//*
//* The default implementation of IApplicationBuilder.
//*
//***************************************************************************

import (
	"regexp"
	"strings"
)

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/http/internal"
)

// ApplicationBuilder can be build processing pipeline of HTTP application;
// Is implementation of IApplicationBuilder
type ApplicationBuilder struct {
	_components collection.List[core.F11[http.RequestHandler, http.RequestHandler]]
	_properties map[string]any
}

func (t *ApplicationBuilder) __Ctor(builder *ApplicationBuilder) {
	properties := make(map[string]any)
	for n, v := range builder._properties {
		properties[n] = v
	}
	t._properties = properties
}

func (t *ApplicationBuilder) Ctor() {
	t._properties = make(map[string]any)
}

func (t *ApplicationBuilder) Ctor_(serviceProvider core.IServiceProvider) {
	t.Ctor()
	t.ApplicationServices().Set(serviceProvider)
}

func (t *ApplicationBuilder) Ctor__(serviceProvider core.IServiceProvider, server any) {
	t.Ctor_(serviceProvider)
	t._properties[serverFeatures] = server
}

// ApplicationServices get or set dependency injection container carry by
// the application pipeline.
func (t *ApplicationBuilder) ApplicationServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		return t._properties[applicationServices].(core.IServiceProvider)
	}, func(s core.IServiceProvider) {
		t._properties[applicationServices] = s
	})
}
// ServerFeatures returns HTTP server feature data of application.
// like address and certificate.
func (t *ApplicationBuilder) ServerFeatures() features.IFeatureCollection {
	return t._properties[serverFeatures].(features.IFeatureCollection)
}
// Properties carried during app construction.
func (t *ApplicationBuilder) Properties() map[string]any { return t._properties }

// Use convergence type middleware  delegation for HTTP pipeline.
func (t *ApplicationBuilder) Use(handler func(next http.RequestHandler) http.RequestHandler) {
	t._components.Add(func(n http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			return handler(n)(c)
		}
	})
}

// UseAsync use expand type middleware delegation for HTTP pipeline.
func (t *ApplicationBuilder) UseAsync(handler func(ctx http.IHttpContext, next http.RequestHandler) threading.Task) {
	t._components.Add(func(n http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			return handler(c, n)
		}
	})
}

// Run the pipeline endpoint delegation and short circuit pipeline,
// After the pipeline delegation is executed here, the middleware
// will no longer be executed afterwards.
func (t *ApplicationBuilder) Run(handler http.RequestHandler) {
	t._components.Add(func(_ http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			return handler(c)
		}
	})
}

// Map path branch for pipeline, the middleware based on path
// matching.
//
// Delegate allows nesting.
func (t *ApplicationBuilder) Map(path string, configure func(app http.IApplicationBuilder)) {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	t.MapWhen(func(c http.IHttpContext) bool {
		if ok, _ := regexp.MatchString("^"+path, c.Request().Path().Get()); ok {
			url := c.Request().Path().Get()
			c.Request().Path().Set(strings.Replace(url, path, "", -1))
			return ok
		}
		return false
	}, configure)
}

// MapWhen is pipeline branch delegation based on definite predicate
// results; When 'predicate' delegation returns true, the request will be mapped
// to the new branch created by delegation handler.
func (t *ApplicationBuilder) MapWhen(predicate func(ctx http.IHttpContext) bool, configure func(app http.IApplicationBuilder)) {
	app := t.New()
	configure(app)
	handler := app.Build()
	t._components.Add(func(next http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			if predicate(c) {
				return handler(c)
			} else {
				return next(c)
			}
		}
	})
}

// UseMiddleware uses the implementation of pipeline middleware based on the
// http.IMiddleware interface, parameter 'middleware' is an instance that implements
// the middleware.IMiddleware interface, parameter 'args' is arguments for
// constructor of middleware.
func (t *ApplicationBuilder) UseMiddleware(instance http.IMiddleware, args ...any) {
	factory := ginject.GetRequiredService[http.IMiddlewareFactory](t.ApplicationServices().Get())
	m := factory.Create(t.ApplicationServices().Get(), core.GetType(instance), args...)
	t.Use(func(next http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			return m.InvokeAsync(c, next)
		}
	})
}

// New instance of IApplicationBuilder based on the current instance.
func (t *ApplicationBuilder) New() http.IApplicationBuilder {
	app := &ApplicationBuilder{}
	app.__Ctor(t)
	return app
}

// Build the HTTP processing delegation for application.
func (t *ApplicationBuilder) Build() http.RequestHandler {
	// first middleware
	factory := ginject.GetRequiredService[http.IMiddlewareFactory](t.ApplicationServices().Get())
	m := factory.Create(t.ApplicationServices().Get(), core.TypeOf[*internal.RequestServicesContainerMiddleware]())
	t._components.Insert(0, func(handler http.RequestHandler) http.RequestHandler {
		return func(context http.IHttpContext) threading.Task {
			return m.InvokeAsync(context, handler)
		}
	})
	// final middleware
	app := func(context http.IHttpContext) threading.Task {
		if !context.Response().HasStarted() {
			context.Response().StatusCode().Set(404)
			return context.Response().StartAsync(nil).ContinueWith(func(states ...any) {
				states[0].(http.IHttpContext).Response().CompleteAsync().Wait()
			}, context)
		}
		return threading.CompletedTask()
	}
	t._components.Reverse().ForEach(func(_ int, f core.F11[http.RequestHandler, http.RequestHandler]) {
		app = f(app)
	})
	return app
}
