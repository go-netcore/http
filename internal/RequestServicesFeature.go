// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

const _init_error = "initialization error: parameter 'factory' cannot be nil"

type RequestServicesFeature struct {
	_mu               sync.Mutex
	_factory          core.IServiceScopeFactory
	_scope            core.IServiceScope
	_services         core.IServiceProvider
	_pRequestServices core.Property[core.IServiceProvider]
}

var _ core.IDisposable = (*RequestServicesFeature)(nil)

func (t *RequestServicesFeature) Ctor() {
	if t._pRequestServices == nil {
		t._pRequestServices = core.PropertyFactory(func() core.IServiceProvider {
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
}

func (t *RequestServicesFeature) Ctor_(factory core.IServiceScopeFactory) {
	if factory == nil {
		panic(core.TypeOf[RequestServicesFeature]().FullName() + _init_error)
	}
	t.Ctor()
	t._factory = factory
}

func (t *RequestServicesFeature) RequestServices() core.Property[core.IServiceProvider] {
	return t._pRequestServices
}

// Dispose releases the request scope when it implements core.IDisposable.
func (t *RequestServicesFeature) Dispose() {
	t._mu.Lock()
	scope := t._scope
	t._scope = nil
	t._services = nil
	t._mu.Unlock()
	if scope == nil {
		return
	}
	if disposable, ok := scope.(core.IDisposable); ok {
		disposable.Dispose()
	}
}
