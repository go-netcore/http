// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package http implements the default HTTP request-processing pipeline for
// GO-NETCORE and adapts the contracts in github.com/go-netcore/abs/http.
//
// The package provides ApplicationBuilder for composing middleware, the
// DefaultHttpContext implementation, request and response adapters, Cookie and
// request-body helpers, and a default 404 terminal handler. It does not listen
// on a socket, parse HTTP/1.1 or HTTP/2 frames, or provide TLS. A host or
// protocol middleware module must create an IHttpContext with the required
// feature collection and invoke the built RequestHandler.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.2 or a compatible version,
// github.com/go-netcore/core v1.0.2 or a compatible version, and
// github.com/go-netcore/ginject v1.0.1 or a compatible version are required.
//
// # Building a pipeline
//
// ApplicationBuilder reads middleware components in registration order and
// returns a RequestHandler from Build. A service provider containing an
// IMiddlewareFactory is required because Build installs request-service
// middleware:
//
//	services := core.New[*ginject.ServiceCollection]()
//	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
//
//	app := core.New[*http.ApplicationBuilder](services.BuildServiceProvider(nil))
//	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
//		return func(ctx abshttp.IHttpContext) threading.Task {
//			return next(ctx)
//		}
//	})
//	app.Run(func(ctx abshttp.IHttpContext) threading.Task {
//		ctx.Response().StatusCode().Set(status.OK)
//		return ctx.Response().WriteAsync("ok", "text/plain; charset=utf-8", "utf-8", nil)
//	})
//
//	handler := app.Build()
//	_ = handler
//
// Build snapshots the configured components, so repeated calls do not add
// duplicate request-service middleware. Use registers wrapping middleware,
// UseAsync registers asynchronous middleware, Run installs a terminal handler,
// Map creates complete-path-segment branches, MapWhen installs predicate-based
// branches, and UseMiddleware resolves an IMiddleware implementation through the
// application's service provider.
//
// # Context and features
//
// DefaultHttpContext creates request, response, and connection adapters from a
// features.IFeatureCollection. The host must initialize the required request and
// response features before the context enters the pipeline. Items returns a
// snapshot; use GetItem, SetItem, and RemoveItem for request-scoped data.
// RequestServices is the request-level service provider, while Session, User,
// WebSocket, and RequestAborted depend on their corresponding optional features
// and the lifetime policy of the host.
//
// # Response lifecycle
//
// Responses transition from idle to starting, started, completing, and
// completed. StartAsync runs OnStarting callbacks before starting the body, and
// CompleteAsync completes the body before running OnCompleted callbacks.
// WriteAsync performs start, write, and completion for one-shot responses.
// Status and header changes are ignored after the response starts. Callback
// panics and body write failures are exposed through the task error contract when
// the concrete task supports it.
//
// # Concurrency
//
// ApplicationBuilder protects component and property access with internal locks.
// Properties returns a snapshot, and concurrent property changes should use
// SetProperty. An IHttpContext belongs to one request and must not be reused
// across requests or accessed arbitrarily by multiple goroutines. Request
// services and feature data must not be used after the request has completed.
//
// # Core Objects
//
//	IApplicationBuilder
//	ApplicationBuilder
//	IHttpContext
//	DefaultHttpContext
package http
