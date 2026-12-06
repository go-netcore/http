package http

import (
	"strings"
	"sync"
	"testing"

	"github.com/go-netcore/core"

	"github.com/go-netcore/abs/http/features"
)

func TestDefaultHttpContextMissingRequestServicesFeature(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)
	if context.RequestServices().Get() != nil {
		t.Fatal("RequestServices should be nil when IServiceProviderFeature is absent")
	}
	defer func() {
		value := recover()
		if value == nil || !strings.Contains(value.(string), "IServiceProviderFeature") {
			t.Fatalf("panic = %v, want IServiceProviderFeature diagnosis", value)
		}
	}()
	context.RequestServices().Set(nil)
}

func TestDefaultHttpContextAbortWithoutLifetimeFeature(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)
	defer func() {
		value := recover()
		if value == nil || !strings.Contains(value.(string), "IHttpRequestLifetimeFeature") {
			t.Fatalf("panic = %v, want IHttpRequestLifetimeFeature diagnosis", value)
		}
	}()
	context.Abort()
}

func TestDefaultHttpContextItemsAreSynchronized(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)

	context.SetItem("key", "value")
	snapshot := context.Items()
	snapshot["key"] = "mutated"
	if value, ok := context.GetItem("key"); !ok || value != "value" {
		t.Fatalf("GetItem(key) = %v, %v, want value", value, ok)
	}
	if value, ok := context.ItemsFeature().GetItem("key"); !ok || value != "value" {
		t.Fatalf("ItemsFeature().GetItem(key) = %v, %v, want shared value", value, ok)
	}

	context.RemoveItem("key")
	if _, ok := context.GetItem("key"); ok {
		t.Fatal("RemoveItem did not remove the item")
	}
}

func TestDefaultHttpContextItemsConcurrentAccess(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(2)
		go func(index int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				context.SetItem(index, j)
				_, _ = context.GetItem(index)
				_ = context.Items()
			}
		}(i)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = context.Items()
			}
		}()
	}
	wg.Wait()
}
