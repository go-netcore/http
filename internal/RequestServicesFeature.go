// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

const _init_error = "initialization error: parameter 'factory' cannot be nil"

type RequestServicesFeature struct {
	_mu       sync.Mutex
	_factory  core.IServiceScopeFactory
	_scope    core.IServiceScope
	_services core.IServiceProvider
}

func (t *RequestServicesFeature) Ctor() {}

func (t *RequestServicesFeature) Ctor_(factory core.IServiceScopeFactory) {
	if factory == nil {
		panic(core.TypeOf[RequestServicesFeature]().FullName() + _init_error)
	}
	t._factory = factory
}

func (t *RequestServicesFeature) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		t._mu.Lock()
		defer t._mu.Unlock()
		if t._services == nil && t._factory != nil {
			t._scope = t._factory.CreateScope()
			if t._scope == nil {
				panic("request service scope factory returned nil")
			}
			t._services = t._scope.ServiceProvider()
			if t._services == nil {
				panic("request service scope returned a nil provider")
			}
		}
		return t._services
	}, func(s core.IServiceProvider) {
		if s == nil {
			panic("request services cannot be nil")
		}
		t._mu.Lock()
		defer t._mu.Unlock()
		t._services = s
	})
}

type serviceScopeCloser interface {
	Close() error
}

type serviceScopeDisposer interface {
	Dispose()
}

// Close releases the request scope when the scope implementation exposes a
// lifecycle hook. The core IServiceScope contract currently has no disposal
// method, so providers without a hook are left to garbage collection.
func (t *RequestServicesFeature) Close() error {
	t._mu.Lock()
	scope := t._scope
	t._scope = nil
	t._services = nil
	t._mu.Unlock()
	if scope == nil {
		return nil
	}
	if closer, ok := scope.(serviceScopeCloser); ok {
		return closer.Close()
	}
	if disposer, ok := scope.(serviceScopeDisposer); ok {
		disposer.Dispose()
	}
	return nil
}
