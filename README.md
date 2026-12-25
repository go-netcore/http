# GO-NETCORE HTTP 处理管线

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/http.svg)](https://pkg.go.dev/github.com/go-netcore/http)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/http.svg?style=flat-square)](https://github.com/go-netcore/http/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`http` 提供 GO-NETCORE 的默认 HTTP 请求处理管线，包括 `ApplicationBuilder`、中间件链、默认请求上下文、请求/响应适配以及 Cookie 和请求体相关实现。模块实现 `github.com/go-netcore/abs/http` 中的契约，但不负责监听端口或解析网络协议。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.8` 或兼容版本。
- `github.com/go-netcore/core v1.0.8` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.7` 或兼容版本。
- 实际运行请求时，需要由 `ghost`、`banality` 或自定义宿主提供 `IHttpContext` 和对应的 Feature 数据。

## 安装

```bash
go get github.com/go-netcore/http@latest
```

## 快速开始

下面的示例构建一个可复用的处理管线。`Build` 返回 `RequestHandler`，但不会启动服务器：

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

`Build` 的替代用法是在宿主启动配置中注册中间件。宿主负责创建请求上下文并调用最终处理器：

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

## 管线能力

- `Use` 注册环绕式中间件，可在调用 `next` 前后执行逻辑。
- `UseAsync` 注册直接接收上下文和 `next` 的异步中间件。
- `Run` 注册管线终点并短路后续组件。
- `Map` 按完整路径段建立分支；分支执行期间设置 `PathBase`，结束后恢复原始路径。
- `MapWhen` 按谓词将请求导入分支管线。
- `UseMiddleware` 通过 `IMiddlewareFactory` 创建并执行 `IMiddleware`。
- `Build` 对组件做快照；重复构建不会重复插入请求服务中间件。未匹配任何终点的请求进入默认 `404` 响应。

## 请求上下文

`DefaultHttpContext` 是 `IHttpContext` 的默认实现。它从宿主提供的 `features.IFeatureCollection` 创建请求、响应和连接对象；服务器或协议中间件必须提供管线所需的基础 Feature。

- `Features()` 返回当前请求的 Feature 集合，上下文创建后不可为空。
- `Items()` 返回请求级数据快照；修改必须使用 `GetItem`、`SetItem` 或 `RemoveItem`。
- `RequestServices()` 表示当前请求的依赖注入容器；请求服务中间件在请求结束时执行可选关闭钩子。
- `Session()`、`User()` 和 `WebSocket()` 依赖对应 Feature；缺少可选 Feature 时按接口约定返回空值或默认对象。
- `RequestAborted()` 提供请求取消令牌，具体取消时机由宿主决定。

## 标准库适配

`DefaultHttpContext.ToStd()` 返回标准库 `*http.Request` 和 `IHttpStandardResponse`，用于在框架管线中执行 `net/http` 风格的处理器：

- 标准请求映射 Method、URL、Proto、Host、Header、Body、RemoteAddr、TransferEncoding 和 Trailer；与 `net/http` 一致，`Host` 和 `Transfer-Encoding` 从 `Header` 移除，分块请求同时移除 `Content-Length`，`ContentLength` 为 `-1`。非分块请求的非法或冲突 `Content-Length` 也映射为 `ContentLength == -1`，避免被误判为空请求体。
- 标准请求的 `Context()` 与 `RequestAborted()` 关联；请求取消时 `Context().Done()` 同步关闭。该 Context 不携带框架 Feature 值。
- HTTPS 请求的 TLS 视图来自 `IHttpsConnectionFeature.ConnectionState()`，包含握手完成标志、TLS 版本、密码套件、ALPN、SNI、对端证书、验证链、OCSP、SCT 和 TLSUnique；缺少该 Feature 时仅回退为握手完成标志和可用客户端证书。
- 分块请求会从 `Trailer` 声明预置标准请求的 Trailer 键，值为 `nil`；Body 读到 EOF 或 Close 后再同步实际值。
- 标准响应转发 Header、状态码和 Body，未显式设置 `Content-Type` 时按首次写入内容探测；实现 `http.Flusher`，宿主支持时还实现 `http.Hijacker`。
- 标准处理器返回后，调用方应先 `CommitHeaders()`，再完成框架响应；处理器成功 Hijack 后 `Loaded()` 为 `true`，调用方接管连接且不得再次完成框架响应。

## 响应生命周期

响应按 `idle -> starting -> started -> completing -> completed` 流转；首次启动被取消时进入 `failed` 终态：

1. `StartAsync` 先执行 `OnStarting` 回调，再启动底层响应体；启动后修改状态码和 Header 不再生效。
2. `WriteBody` 直接写入响应体；未开始时先进入内存缓冲。
3. `CompleteAsync` 完成底层响应体，再执行 `OnCompleted` 回调。
4. `WriteAsync` 依次执行启动、写入和完成，适合一次性响应。
5. 回调 panic 和写入错误转为任务错误；写入失败仍会尽量完成响应，避免上层永久等待。
6. 正常路径下，`OnStarting`/`OnCompleted` 回调在调用方协程同步执行。回调可以重入 `StartAsync`/`CompleteAsync`，但不得同步等待正在执行当前回调的响应任务。
7. 启动在响应体开始前被取消时，响应进入失败终态；支持的响应体会执行中止清理，且不会再调用 `CompleteAsync`。

## 并发与生命周期

`ApplicationBuilder` 的组件和属性访问由内部锁保护，`Properties()` 返回快照；并发修改应使用 `SetProperty`。`Build` 可以在管线配置稳定后重复调用。

`IHttpContext` 属于单个请求，不应跨请求复用或在同一请求内被多个 goroutine 任意并发访问。请求级 Feature、中间件和响应回调的生命周期由宿主和管线共同管理；请求结束后，调用方不得继续使用该上下文或访问已关闭的请求服务。

## 当前限制

- `http` 不监听 TCP、不解析 HTTP/1.1 或 HTTP/2 帧，也不负责 TLS。
- 请求和响应依赖宿主提供的 Feature 完整性；缺少必需 Feature 时会 panic 或返回错误。
- 任务模型不提供统一错误类型；错误可观测性取决于具体 `threading.Task` 实现。
- `ToStd` 创建的是当前请求的适配视图，不复制框架 Feature，也不负责执行标准处理器或自动完成响应。
- Session、认证授权和 WebSocket 的具体实现位于其他模块，本模块只提供上下文入口和契约适配。
- `Map` 只按路径段匹配，不提供路由参数、HTTP 方法匹配或优先级排序。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/http)
- [指南](https://doc.go-netcore.net/cn/http)
- [源码仓库](https://github.com/go-netcore/http)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
