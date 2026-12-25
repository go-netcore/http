package internal

import (
	"testing"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

func TestRequestServicesFeatureIsLazyAndDisposesScope(t *testing.T) {
	factory := &fakeScopeFactory{}
	feature := core.New[*RequestServicesFeature](factory)
	if feature.RequestServices() != feature.RequestServices() {
		t.Fatal("RequestServices returned different property instances")
	}
	if factory.Created() != 0 {
		t.Fatal("scope was created before RequestServices was read")
	}

	first := feature.RequestServices().Get()
	second := feature.RequestServices().Get()
	if first == nil || first != second {
		t.Fatal("RequestServices did not return one stable provider")
	}
	if factory.Created() != 1 {
		t.Fatalf("scope created %d times, want 1", factory.Created())
	}
	feature.Dispose()
	if factory.scope.Closed() != 1 {
		t.Fatalf("scope disposed %d times, want 1", factory.scope.Closed())
	}
}

func TestRequestServicesMiddlewareCreatesLazilyAndDisposes(t *testing.T) {
	factory := &fakeScopeFactory{}
	collection := core.New[*features.FeatureCollection]()
	ctx := &fakeFeatureContext{features: collection}
	middleware := core.New[*RequestServicesContainerMiddleware](factory)

	nextCalled := false
	next := func(context abshttp.IHttpContext) threading.Task {
		nextCalled = true
		if factory.Created() != 0 {
			t.Fatal("request scope was created before first access")
		}
		feature := context.Features().Get(core.TypeOf[features.IServiceProviderFeature]()).(features.IServiceProviderFeature)
		if feature.RequestServices().Get() == nil {
			t.Fatal("request services are nil")
		}
		if factory.Created() != 1 {
			t.Fatalf("scope created %d times, want 1", factory.Created())
		}
		return threading.CompletedTask()
	}

	middleware.InvokeAsync(ctx, next).Wait()
	if !nextCalled {
		t.Fatal("next handler was not called")
	}
	if factory.scope.Closed() != 1 {
		t.Fatalf("scope disposed %d times, want 1", factory.scope.Closed())
	}
}

type fakeFeatureContext struct {
	abshttp.IHttpContext
	features features.IFeatureCollection
}

func (t *fakeFeatureContext) Features() features.IFeatureCollection { return t.features }
