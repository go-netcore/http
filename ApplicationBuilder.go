// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	"errors"
	"fmt"
	"strings"
	"sync"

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
	_mu         sync.RWMutex
}

func (t *ApplicationBuilder) __Ctor(builder *ApplicationBuilder) {
	builder._mu.RLock()
	properties := make(map[string]any)
	for n, v := range builder._properties {
		properties[n] = v
	}
	builder._mu.RUnlock()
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
	t._mu.Lock()
	t._properties[serverFeatures] = server
	t._mu.Unlock()
}

// ApplicationServices get or set dependency injection container carry by
// the application pipeline.
func (t *ApplicationBuilder) ApplicationServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		t._mu.RLock()
		defer t._mu.RUnlock()
		provider, ok := t._properties[applicationServices].(core.IServiceProvider)
		if !ok || provider == nil {
			panic("application services are not configured")
		}
		return provider
	}, func(s core.IServiceProvider) {
		if s == nil {
			panic("application services cannot be nil")
		}
		t._mu.Lock()
		defer t._mu.Unlock()
		t._properties[applicationServices] = s
	})
}

// ServerFeatures returns HTTP server feature data of application.
// like address and certificate.
func (t *ApplicationBuilder) ServerFeatures() features.IFeatureCollection {
	t._mu.RLock()
	defer t._mu.RUnlock()
	server, ok := t._properties[serverFeatures].(features.IFeatureCollection)
	if !ok || server == nil {
		panic("server features are not configured")
	}
	return server
}

// Properties 返回用户属性快照。框架内部条目不会暴露，
// 调用方无法通过返回值替换应用服务或服务器 Feature。
func (t *ApplicationBuilder) Properties() map[string]any {
	t._mu.RLock()
	defer t._mu.RUnlock()
	properties := make(map[string]any, len(t._properties))
	for key, value := range t._properties {
		if key == applicationServices || key == serverFeatures {
			continue
		}
		properties[key] = value
	}
	return properties
}

// SetProperty 设置用户属性；内部保留键会被拒绝。
func (t *ApplicationBuilder) SetProperty(key string, value any) {
	if key == applicationServices || key == serverFeatures {
		panic("application builder property is reserved: " + key)
	}
	t._mu.Lock()
	if t._properties == nil {
		t._properties = make(map[string]any)
	}
	t._properties[key] = value
	t._mu.Unlock()
}

// GetProperty 读取用户属性；内部保留键始终不可见。
func (t *ApplicationBuilder) GetProperty(key string) (any, bool) {
	if key == applicationServices || key == serverFeatures {
		return nil, false
	}
	t._mu.RLock()
	defer t._mu.RUnlock()
	value, ok := t._properties[key]
	return value, ok
}

// Use convergence type middleware  delegation for HTTP pipeline.
func (t *ApplicationBuilder) Use(handler func(next http.RequestHandler) http.RequestHandler) {
	if handler == nil {
		panic("pipeline middleware cannot be nil")
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	t._components.Add(func(n http.RequestHandler) http.RequestHandler {
		if n == nil {
			panic("pipeline next handler cannot be nil")
		}
		middleware := handler(n)
		if middleware == nil {
			panic("pipeline middleware returned a nil handler")
		}
		return middleware
	})
}

// UseAsync use expand type middleware delegation for HTTP pipeline.
func (t *ApplicationBuilder) UseAsync(handler func(ctx http.IHttpContext, next http.RequestHandler) threading.Task) {
	if handler == nil {
		panic("pipeline middleware cannot be nil")
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	t._components.Add(func(n http.RequestHandler) http.RequestHandler {
		if n == nil {
			panic("pipeline next handler cannot be nil")
		}
		return func(c http.IHttpContext) threading.Task {
			return handler(c, n)
		}
	})
}

// Run the pipeline endpoint delegation and short circuit pipeline,
// After the pipeline delegation is executed here, the middleware
// will no longer be executed afterwards.
func (t *ApplicationBuilder) Run(handler http.RequestHandler) {
	if handler == nil {
		panic("pipeline run handler cannot be nil")
	}
	t._mu.Lock()
	defer t._mu.Unlock()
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
	if configure == nil {
		panic("map configure cannot be nil")
	}
	path = normalizeMapPath(path)
	app := t.New()
	configure(app)
	handler := app.(*ApplicationBuilder).build(false)

	t._mu.Lock()
	defer t._mu.Unlock()
	t._components.Add(func(next http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			if c.Features() == nil || c.Features().Get(core.TypeOf[features.IHttpRequestFeature]()) == nil {
				// HTTP/2 prior knowledge 等连接级上下文尚未创建逻辑请求，
				// 路径分支必须先放行，由协议中间件接管并生成 stream 上下文。
				return next(c)
			}
			request := c.Request()
			remaining, ok := matchPathPrefix(request.Path().Get(), path)
			if !ok {
				return next(c)
			}

			oldPath := request.Path().Get()
			oldPathBase := request.PathBase().Get()
			if path != "/" {
				request.PathBase().Set(combinePathBase(oldPathBase, path))
				request.Path().Set(remaining)
			}
			restore := func() {
				request.PathBase().Set(oldPathBase)
				request.Path().Set(oldPath)
			}
			return invokeMappedBranch(c, handler, restore)
		}
	})
}

// MapWhen is pipeline branch delegation based on definite predicate
// results; When 'predicate' delegation returns true, the request will be mapped
// to the new branch created by delegation handler.
func (t *ApplicationBuilder) MapWhen(predicate func(ctx http.IHttpContext) bool, configure func(app http.IApplicationBuilder)) {
	if predicate == nil {
		panic("map predicate cannot be nil")
	}
	if configure == nil {
		panic("map configure cannot be nil")
	}
	app := t.New()
	configure(app)
	handler := app.(*ApplicationBuilder).build(false)
	t._mu.Lock()
	defer t._mu.Unlock()
	t._components.Add(func(next http.RequestHandler) http.RequestHandler {
		return func(c http.IHttpContext) threading.Task {
			if c.Features() == nil || c.Features().Get(core.TypeOf[features.IHttpRequestFeature]()) == nil {
				return next(c)
			}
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
	if instance == nil {
		panic("middleware instance cannot be nil")
	}
	factory := ginject.GetRequiredService[http.IMiddlewareFactory](t.ApplicationServices().Get())
	m := factory.Create(t.ApplicationServices().Get(), core.GetType(instance), args...)
	if m == nil {
		panic("middleware factory returned nil")
	}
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
	return t.build(true)
}

func (t *ApplicationBuilder) build(withRequestServices bool) http.RequestHandler {
	t._mu.RLock()
	components := t._components.ToArray()
	t._mu.RUnlock()

	app := func(context http.IHttpContext) (r threading.Task) {
		defer func() {
			if recovered := recover(); recovered != nil {
				r = threading.FromError(
					fmt.Errorf("fallback response panicked: %v", recovered),
				)
			}
		}()
		if !context.Response().HasStarted() {
			context.Response().StatusCode().Set(404)
		}
		if !context.Response().HasStarted() {
			startTask := context.Response().StartAsync(nil)
			if !isTerminal(startTask) {
				return threading.RunTaskWithError(func(...any) error {
					if err := taskResultError(startTask); err != nil {
						return err
					}
					return taskResultError(context.Response().CompleteAsync())
				}, nil)
			}
			if err := taskResultError(startTask); err != nil {
				return threading.FromError(err)
			}
		}

		completeTask := context.Response().CompleteAsync()
		if !isTerminal(completeTask) {
			return threading.RunTaskWithError(func(...any) error {
				return taskResultError(completeTask)
			}, nil)
		}
		if err := taskResultError(completeTask); err != nil {
			return threading.FromError(err)
		}
		return threading.CompletedTask()
	}
	for i := len(components) - 1; i >= 0; i-- {
		next := components[i](app)
		if next == nil {
			panic("pipeline component produced a nil handler")
		}
		app = next
	}
	if !withRequestServices {
		return app
	}

	factory := ginject.GetRequiredService[http.IMiddlewareFactory](t.ApplicationServices().Get())
	m := factory.Create(t.ApplicationServices().Get(), core.TypeOf[*internal.RequestServicesContainerMiddleware]())
	if m == nil {
		panic("middleware factory returned nil request services middleware")
	}
	return func(context http.IHttpContext) threading.Task {
		return m.InvokeAsync(context, app)
	}
}

func taskResultError(task threading.Task) error {
	if task == nil {
		return nil
	}
	task.Wait()
	if failed, ok := task.(threading.TaskWithError); ok {
		if err := failed.Error(); err != nil {
			return err
		}
	}
	if task.IsCanceled() {
		return errors.New("http task was canceled")
	}
	return nil
}

func normalizeMapPath(path string) string {
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

func matchPathPrefix(requestPath, prefix string) (string, bool) {
	if prefix == "/" {
		return requestPath, true
	}
	if requestPath == prefix {
		return "", true
	}
	if strings.HasPrefix(requestPath, prefix) && len(requestPath) > len(prefix) && requestPath[len(prefix)] == '/' {
		return requestPath[len(prefix):], true
	}
	return "", false
}

func combinePathBase(pathBase, path string) string {
	if pathBase == "" || pathBase == "/" {
		return path
	}
	return strings.TrimSuffix(pathBase, "/") + path
}
func invokeMappedBranch(
	ctx http.IHttpContext,
	handler http.RequestHandler,
	restore func(),
) threading.Task {
	task, panicked, panicValue := callMappedBranchHandler(handler, ctx)
	if panicked {
		return restoreMappedBranch(restore, threading.FromError(
			fmt.Errorf("mapped pipeline branch panicked: %v", panicValue),
		))
	}
	if task == nil {
		return restoreMappedBranch(restore, threading.FromError(
			errors.New("mapped pipeline branch returned a nil task"),
		))
	}
	if isTerminal(task) {
		// 保持原 Map 行为：分支 Task 的错误和取消状态不向外传播。
		return restoreMappedBranch(restore, threading.CompletedTask())
	}
	return threading.RunTask(func(...any) {
		defer restore()
		task.Wait()
	}, nil)
}

func callMappedBranchHandler(
	handler http.RequestHandler,
	ctx http.IHttpContext,
) (task threading.Task, panicked bool, panicValue any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicked = true
			panicValue = recovered
		}
	}()
	task = handler(ctx)
	return
}

func restoreMappedBranch(
	restore func(),
	result threading.Task,
) (task threading.Task) {
	defer func() {
		if recovered := recover(); recovered != nil {
			task = threading.FromError(
				fmt.Errorf("mapped pipeline branch restore panicked: %v", recovered),
			)
		}
	}()
	restore()
	return result
}

func isTerminal(task threading.Task) bool {
	return task == nil || task.IsCompleted() || task.IsCanceled()
}
