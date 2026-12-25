// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"fmt"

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
	task, err := t.invoke(ctx, next)
	if err != nil {
		_ = t.disposeFeature(feature)
		return threading.FromError(err)
	}

	if t.terminal(task) {
		return t.complete(task, feature)
	}
	return threading.RunTaskWithError(func(states ...any) error {
		result := responseTaskError(task)
		if err := t.disposeFeature(feature); err != nil && result == nil {
			result = err
		}
		return result
	}, nil)
}

func (t *RequestServicesContainerMiddleware) invoke(ctx http.IHttpContext, next http.RequestHandler) (task threading.Task, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("request services middleware: next handler panicked: %v", recovered)
		}
	}()
	return next(ctx), nil
}
func (t *RequestServicesContainerMiddleware) complete(task threading.Task, feature *RequestServicesFeature) threading.Task {
	err := responseTaskError(task)
	if disposeErr := t.disposeFeature(feature); err == nil {
		err = disposeErr
	}
	if err != nil {
		return threading.FromError(err)
	}
	return threading.CompletedTask()
}
func (t *RequestServicesContainerMiddleware) disposeFeature(feature *RequestServicesFeature) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("request services middleware: dispose scope panicked: %v", recovered)
		}
	}()
	feature.Dispose()
	return nil
}
func (t *RequestServicesContainerMiddleware) terminal(task threading.Task) bool {
	return task == nil || task.IsCompleted() || task.IsCanceled()
}
