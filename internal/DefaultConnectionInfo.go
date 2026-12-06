// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "crypto/tls"
import (
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
)

type connectionInterfaces struct {
	Connection    features.IHttpConnectionFeature
	TlsConnection features.IHttpsConnectionFeature
}

type DefaultConnectionInfo struct {
	_features    *features.FeatureReferences[connectionInterfaces]
	_certificate []tls.Certificate
}

func (t *DefaultConnectionInfo) Ctor() {}

func (t *DefaultConnectionInfo) Ctor_(feature features.IFeatureCollection) {
	t._features = &features.FeatureReferences[connectionInterfaces]{}
	t._features.CtorCollection(feature)
}

func (t *DefaultConnectionInfo) HttpConnectionFeature() features.IHttpConnectionFeature {
	return features.Fetch[connectionInterfaces, features.IHttpConnectionFeature, any](t._features, &t._features.Cache.Connection, nil, nil)
}

func (t *DefaultConnectionInfo) TlsConnectionFeature() features.IHttpsConnectionFeature {
	return features.Fetch[connectionInterfaces, features.IHttpsConnectionFeature, any](t._features, &t._features.Cache.TlsConnection, nil, nil)
}
func (t *DefaultConnectionInfo) ConnectionId() core.Property[string] {
	return t.HttpConnectionFeature().ConnectionId()
}
func (t *DefaultConnectionInfo) RemoteIpAddress() core.Property[string] {
	return t.HttpConnectionFeature().RemoteAddress()
}
func (t *DefaultConnectionInfo) RemotePort() core.Property[int] {
	return t.HttpConnectionFeature().RemotePort()
}

func (t *DefaultConnectionInfo) LocalAddress() core.Property[string] {
	return t.HttpConnectionFeature().LocalAddress()
}

func (t *DefaultConnectionInfo) LocalPort()	core.Property[int] {
	return t.HttpConnectionFeature().LocalPort()
}

func (t *DefaultConnectionInfo) ClientCertificates() core.Property[[]tls.Certificate] {
	return core.PropertyFactory(func() []tls.Certificate {
		return t._certificate
	}, func(certificates []tls.Certificate) {
		t._certificate = certificates
	})
}

