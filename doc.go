// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

// Package http implements HTTP processing pipeline.
//
// # Overview
//
// The package is one of the core extensions for the framework. It
// implements the default builder ApplicationBuilder to construct
// an HTTP processing pipeline (RequestHandler). The RequestHandler
// pipeline requires that the HTTP context must be an implementation
// of IHttpContext. Additionally, the context must contain necessary
// feature data, which is typically provided by the context provider
// (such as the server) or can be customized by third parties according
// to their specific HTTP context requirements.
//
// # Built the pipeline
//
// The ApplicationBuilder is the default implementation of
// IApplicationBuilder, used for configuring and building
// HTTP pipelines.
//
//		// create contract collection of DI
//		var services ginject.IServiceCollection = core.New[*ginject.ServiceCollection]()
//
//		// create container of feature data of builder
//		var f features.IFeatureCollection = core.New[*features.FeatureCollection]()
//
//		// create builder for HTTP pipeline
//		var app IApplicationBuilder = core.New[*ApplicationBuilder](services.BuildServiceProvider, f)
//
//		// convergence type delegation for HTTP pipeline
//		app.Use(func(next http.RequestHandler) http.RequestHandler {
//		    return func(context http.IHttpContext) task.Task {
//		        // do something...
//		        return next(context)
//		    }
//		})
//
//		// expand type delegation for HTTP pipeline:
//		app.UseAsync(func(context http.IHttpContext, next http.RequestHandler) task.Task {
//		    // do something...
//		    return next(context)
//		})
//
//		// the request should no longer be passed down, and the processing of the HTTP
//		// response should be completed in this delegation
//		app.Run(func(context http.IHttpContext) task.Task) {
//		    // do something...
//		    return context.Response().WriteAsync("success", nil).Await()
//		}
//
//		// this method will create a pipeline branch, and when the path matches,
//		// it will enter the branch pipeline; Can be nested:
//		app.Map("/api", func(branch http.IApplicationBuilder) {
//		    branch.Map("/path1", func(scope http.IApplicationBuilder) {
//		        scope.Use(...)
//		        scope.UseAsync(...)
//		        scope.Run(func(context http.IHttpContext) task.Task {
//		            // do something...
//		            return context.Response().WriteAsync("some content", nil).Await()
//		        })
//		    })
//		    branch.Map("/path2", func(scope http.IApplicationBuilder) {
//		        scope.Use(...)
//		        scope.UseAsync(...)
//		        scope.Run(func(context http.IHttpContext) task.Task {
//		            // do something...
//		            return context.Response().WriteAsync("some content", nil).Await()
//		        })
//		    })
//		})
//
//		// pipeline branch delegation based on predicate results
//		app.MapWhen(func(context http.IHttpContext) bool {
//		    return context.Request().Path().Get() == "/your-path"
//		}, func(scope http.IApplicationBuilder) {
//		    scope.Use(...)
//		    scope.UseAsync(...)
//		    scope.Map(...)
//		    scope.Run(func(context http.IHttpContext) task.Task {
//		        return context.Response().WriteAsync("map when execute", nil).Await()
//		    })
//		})
//
//		// pipeline middleware delegation based on IMiddleware interface, the parameter
//		// is an instance that implements IMiddleware
//		app.UseMiddleware(&MyMiddleware{})
//
//		// create an instance of type http.IApplicationBuilder based on the current
//		// instance
//		var nBuilder IApplicationBuilder = app.New()
//
//		// build a fully configured HTTP pipeline
// 		var handler http.RequestHandler = app.Build()
//
//		// simulate an instance that implements IHttpContextFactory
//		var factory IHttpContextFactory
//
//		// create factory of HTTP context
//		var application IHttpApplication = core.New[*DefaultApplication](handler, factory)
//
//		// create container of feature data of context
//		var fs features.IFeatureCollection = &features.FeatureCollection{}
//		fs.Set(...) // feature data carried by context
//		fs.Set(...) // feature data carried by context
//		...
//
//		// create HTTP context
//		var ctx IHttpContext = application.CreateContext(fs)
//
//		// processing HTTP message
//		application.ProcessRequestAsync(ctx)
//
// # HTTP context
//
// The package provides a default implementation of the IHttpContext
// interface, DefaultHttpContext, as the default HTTP context, and it
// is public for external extension.
//
// The external extension of the HTTP context be like:
//
//		type ExtendHttpContext struct {
//		    // inherit
//		    DefaultHttpContext
//			// ...some extensions
//			// ...
//		}
//
// # Core Object
//
// IApplicationBuilder,
// ApplicationBuilder,
// IHttpContext,
// DefaultHttpContext
package http
// @ Create by 18lii 2023-1-10