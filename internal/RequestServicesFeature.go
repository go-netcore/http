// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

const _init_error = "initialization error: parameter 'services' cannot be nil"

type RequestServicesFeature struct {
	_services core.IServiceProvider
}

func (t *RequestServicesFeature) Ctor() {}

func (t *RequestServicesFeature) Ctor_(services core.IServiceProvider) {
	if services == nil {
		panic(core.TypeOf[RequestServicesFeature]().FullName() + _init_error)
	}
	t._services = services
}

func (t *RequestServicesFeature) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		return t._services
	}, func(s core.IServiceProvider) {
		t._services = s
	})
}
