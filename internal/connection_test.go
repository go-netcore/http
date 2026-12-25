package internal

import (
	"crypto/tls"
	"testing"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
)

func TestConnectionClientCertificatesPrebuiltProperty(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpsConnectionFeature](), &connectionTestTLSFeature{
		certificates: []tls.Certificate{{}},
	})
	connection := &DefaultConnectionInfo{}
	connection.Ctor_(collection)

	property := connection.ClientCertificates()
	if property != connection.ClientCertificates() {
		t.Fatal("ClientCertificates property was not prebuilt")
	}
	if got := property.Get(); len(got) != 1 {
		t.Fatalf("ClientCertificates.Get() = %d certificates, want 1", len(got))
	}

	override := []tls.Certificate{{}, {}}
	property.Set(override)
	if got := connection.ClientCertificates().Get(); len(got) != len(override) {
		t.Fatalf("ClientCertificates.Get() after Set = %d certificates, want %d", len(got), len(override))
	}
}

type connectionTestTLSFeature struct {
	certificates []tls.Certificate
}

func (t *connectionTestTLSFeature) ClientCertificates() core.Property[[]tls.Certificate] {
	return core.PropertyFactory(func() []tls.Certificate {
		return t.certificates
	}, func(value []tls.Certificate) {
		t.certificates = value
	})
}

func (t *connectionTestTLSFeature) ConnectionState() tls.ConnectionState {
	return tls.ConnectionState{}
}
