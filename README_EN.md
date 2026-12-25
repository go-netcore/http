# GO-NETCORE HTTP Pipeline

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/http.svg)](https://pkg.go.dev/github.com/go-netcore/http)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/http.svg?style=flat-square)](https://github.com/go-netcore/http/tags)

<div align="left">

[中文](README.md) | English

</div>

`http` provides the default GO-NETCORE HTTP request-processing pipeline, including `ApplicationBuilder`, middleware composition, the default request context, request/response adapters, and Cookie and request-body helpers. The module implements the contracts in `github.com/go-netcore/abs/http`, but it does not listen on ports or parse network protocols.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.8` or a compatible version.
- `github.com/go-netcore/core v1.0.8` or a compatible version.
- `github.com/go-netcore/ginject v1.0.7` or a compatible version.
- Processing real requests requires `ghost`, `banality`, or a custom host to provide an `IHttpContext` and its feature data.

## Installation

```bash
go get github.com/go-netcore/http@latest
```

## Quick Start

The following example builds a reusable processing pipeline. `Build` returns a `RequestHandler`; it does not start a server:

```go
package main

import (
	"fmt"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/status"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	netcorehttp "github.com/go-netcore/http"
)

func main() {
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)

	app := core.New[*netcorehttp.ApplicationBuilder](services.BuildServiceProvider())
	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
		return func(ctx abshttp.IHttpContext) threading.Task {
			ctx.Response().Headers().Set("X-Content-Type-Options", "nosniff")
			return next(ctx)
		}
	})
	app.Run(func(ctx abshttp.IHttpContext) threading.Task {
		ctx.Response().StatusCode().Set(status.OK)
		return ctx.Response().WriteAsync("ok", "text/plain; charset=utf-8", "utf-8", nil)
	})

	handler := app.Build()
	fmt.Printf("pipeline ready: %T\n", handler)
}
```

The other common integration point is host startup configuration. The host creates request contexts and invokes the final handler:

```go
func configure(app abshttp.IApplicationBuilder) {
	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
		return func(ctx abshttp.IHttpContext) threading.Task {
			return next(ctx)
		}
	})
	app.Run(func(ctx abshttp.IHttpContext) threading.Task {
		return ctx.Response().WriteAsync("hello", "text/plain; charset=utf-8", "utf-8", nil)
	})
}
```

## Pipeline Features

- `Use` registers wrapping middleware that can run before and after `next`.
- `UseAsync` registers asynchronous middleware with direct access to the context and `next`.
- `Run` registers a terminal handler and short-circuits later components.
- `Map` creates branches that match complete path segments. `PathBase` is set while the branch runs and the original path is restored afterward.
- `MapWhen` selects a branch through a predicate.
- `UseMiddleware` constructs middleware through `IMiddlewareFactory`.
- `Build` snapshots pipeline components; repeated builds do not duplicate request-service middleware. Unmatched requests receive the default `404` response.

## Request Context

`DefaultHttpContext` is the default `IHttpContext` implementation. It creates request, response, and connection objects from the host-provided `features.IFeatureCollection`; the server or protocol middleware must provide the base features required by the pipeline.

- `Features()` returns the current request feature collection and must be initialized before the context is used.
- `Items()` returns a request-item snapshot; use `GetItem`, `SetItem`, or `RemoveItem` for mutation.
- `RequestServices()` represents the current request's dependency-injection container; request-service middleware invokes an optional close hook when the request completes.
- `Session()`, `User()`, and `WebSocket()` depend on their corresponding features and follow the interface behavior when an optional feature is unavailable.
- `RequestAborted()` exposes the request cancellation token; the host decides when cancellation occurs.

## Standard-Library Adapter

`DefaultHttpContext.ToStd()` returns a standard `*http.Request` and an `IHttpStandardResponse` so a `net/http`-style handler can run inside the framework pipeline:

- The standard request maps Method, URL, Proto, Host, Header, Body, RemoteAddr, TransferEncoding, and Trailer. As in `net/http`, `Host` and `Transfer-Encoding` are removed from Header; chunked requests also remove `Content-Length` and have `ContentLength == -1`. Malformed or conflicting non-chunked `Content-Length` fields also map to `ContentLength == -1` so they are not mistaken for an empty body.
- The standard request's `Context()` is linked to `RequestAborted()` and is canceled with it. The context does not carry framework feature values.
- The HTTPS TLS view comes from `IHttpsConnectionFeature.ConnectionState()` and includes the handshake status, TLS version, cipher suite, ALPN, SNI, peer certificates, verified chains, OCSP, SCTs, and TLSUnique. When the feature is unavailable, it falls back to the handshake flag and available client certificates.
- Chunked requests predeclare trailer keys from the `Trailer` header with nil values. Actual trailer values are copied after the body reaches EOF or is closed.
- The standard response forwards headers, status, and body writes. It detects `Content-Type` from the first non-empty write when none was set, implements `http.Flusher`, and implements `http.Hijacker` when the host supports connection takeover.
- After the standard handler returns, callers must call `CommitHeaders()` and then complete the framework response. After a successful hijack, `Loaded()` is `true`; the caller owns the connection and must not complete the framework response again.

## Response Lifecycle

A response transitions through `idle -> starting -> started -> completing -> completed`; a start canceled before the body starts enters the `failed` terminal state:

1. `StartAsync` runs `OnStarting` callbacks before starting the underlying body. Status and header changes no longer take effect after the response starts.
2. `WriteBody` writes directly to the response body, or to an in-memory buffer before the response starts.
3. `CompleteAsync` completes the underlying body and then runs `OnCompleted` callbacks.
4. `WriteAsync` performs start, write, and completion for one-shot responses.
5. Callback panics and write failures become task errors. A write failure still attempts to complete the response so callers do not wait forever.
6. On the normal path, `OnStarting` and `OnCompleted` callbacks execute synchronously on the caller's goroutine. Callbacks may reenter `StartAsync` or `CompleteAsync`, but must not synchronously wait for the response task that is currently invoking them.
7. If the response is canceled before the body starts, it enters the failed terminal state. Bodies that support abort cleanup are aborted, and `CompleteAsync` is not called.

## Concurrency and Lifetime

`ApplicationBuilder` protects component and property access with internal locks, and `Properties()` returns a snapshot. Concurrent property changes must use `SetProperty`. `Build` may be called repeatedly after the pipeline configuration is stable.

An `IHttpContext` belongs to one request. It must not be reused across requests or accessed arbitrarily by multiple goroutines within one request. The host and pipeline manage request features, middleware, and response callbacks; callers must not use a context or its closed request services after the request ends.

## Current Limitations

- `http` does not listen on TCP, parse HTTP/1.1 or HTTP/2 frames, or provide TLS.
- Requests and responses require complete host-provided features; missing required features may panic or return errors.
- The task model has no unified error type; error visibility depends on the concrete `threading.Task` implementation.
- `ToStd` creates an adapter view for the current request. It does not copy framework features, execute a standard handler, or complete the framework response automatically.
- Session, authentication/authorization, and WebSocket implementations live in other modules; this module exposes contexts and contract adapters.
- `Map` matches only complete path segments and does not provide route parameters, HTTP-method matching, or route precedence.

## Documentation

- [API Reference](https://pkg.go.dev/github.com/go-netcore/http)
- [Guides](https://doc.go-netcore.net/en/http)
- [Source Repository](https://github.com/go-netcore/http)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
