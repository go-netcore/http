package http

import (
	"strings"
	"sync"
	"testing"

	"github.com/go-netcore/abs/http/session"
	"github.com/go-netcore/abs/security"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"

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

func TestDefaultHttpContextPrebuiltPropertiesTrackFeatureReplacement(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)

	requestServices := context.RequestServices()
	requestAborted := context.RequestAborted()
	currentSession := context.Session()
	user := context.User()
	if requestServices != context.RequestServices() ||
		requestAborted != context.RequestAborted() ||
		currentSession != context.Session() ||
		user != context.User() {
		t.Fatal("context properties were not prebuilt")
	}
	if requestServices.Get() != nil || requestAborted.Get() != nil || currentSession.Get() != nil {
		t.Fatal("missing features should return nil")
	}
	if user.Get() == nil {
		t.Fatal("missing authentication feature should return an empty principal")
	}

	provider := &contextTestServiceProvider{}
	collection.Set(core.TypeOf[features.IServiceProviderFeature](), &contextTestServiceFeature{value: provider})
	if got := requestServices.Get(); got != provider {
		t.Fatalf("RequestServices.Get() = %v, want %v", got, provider)
	}
	replacementProvider := &contextTestServiceProvider{}
	collection.Set(core.TypeOf[features.IServiceProviderFeature](), &contextTestServiceFeature{value: replacementProvider})
	if got := requestServices.Get(); got != replacementProvider {
		t.Fatalf("RequestServices.Get() after replacement = %v, want %v", got, replacementProvider)
	}

	firstSource := threading.NewCancellationTokenSource()
	collection.Set(core.TypeOf[features.IHttpRequestLifetimeFeature](), &contextTestLifetimeFeature{token: firstSource.Token()})
	if got := requestAborted.Get(); got != firstSource.Token() {
		t.Fatalf("RequestAborted.Get() = %v, want %v", got, firstSource.Token())
	}
	secondSource := threading.NewCancellationTokenSource()
	collection.Set(core.TypeOf[features.IHttpRequestLifetimeFeature](), &contextTestLifetimeFeature{token: secondSource.Token()})
	if got := requestAborted.Get(); got != secondSource.Token() {
		t.Fatalf("RequestAborted.Get() after replacement = %v, want %v", got, secondSource.Token())
	}

	firstSession := &contextTestSession{id: "first"}
	sessionFeature := &contextTestSessionFeature{value: firstSession}
	collection.Set(core.TypeOf[session.ISessionFeature](), sessionFeature)
	if got := currentSession.Get(); got != firstSession {
		t.Fatalf("Session.Get() = %v, want %v", got, firstSession)
	}
	replacementSession := &contextTestSession{id: "replacement"}
	currentSession.Set(replacementSession)
	if got := sessionFeature.value; got != replacementSession {
		t.Fatalf("Session.Set() stored %v, want %v", got, replacementSession)
	}
	if got := currentSession.Get(); got != replacementSession {
		t.Fatalf("Session.Get() after Set = %v, want %v", got, replacementSession)
	}

	firstPrincipal := &security.ClaimsPrincipal{}
	authFeature := &contextTestAuthFeature{principal: firstPrincipal}
	collection.Set(core.TypeOf[features.IHttpAuthenticationFeature](), authFeature)
	if got := user.Get(); got != firstPrincipal {
		t.Fatalf("User.Get() = %v, want %v", got, firstPrincipal)
	}
	replacementPrincipal := &security.ClaimsPrincipal{}
	user.Set(replacementPrincipal)
	if authFeature.principal != replacementPrincipal {
		t.Fatalf("User.Set() stored %v, want %v", authFeature.principal, replacementPrincipal)
	}
	if got := user.Get(); got != replacementPrincipal {
		t.Fatalf("User.Get() after Set = %v, want %v", got, replacementPrincipal)
	}
}

func TestDefaultHttpContextCopyKeepsFeatureReferences(t *testing.T) {
	firstCollection := core.New[*features.FeatureCollection]()
	firstProvider := &contextTestServiceProvider{}
	firstCollection.Set(core.TypeOf[features.IServiceProviderFeature](), &contextTestServiceFeature{value: firstProvider})
	context := core.New[*DefaultHttpContext](firstCollection)
	copied := *context

	secondCollection := core.New[*features.FeatureCollection]()
	secondProvider := &contextTestServiceProvider{}
	secondCollection.Set(core.TypeOf[features.IServiceProviderFeature](), &contextTestServiceFeature{value: secondProvider})
	context.Ctor_(secondCollection)

	if got := copied.RequestServices().Get(); got != firstProvider {
		t.Fatalf("copied RequestServices.Get() = %v, want %v", got, firstProvider)
	}
	if got := context.RequestServices().Get(); got != secondProvider {
		t.Fatalf("reinitialized RequestServices.Get() = %v, want %v", got, secondProvider)
	}
	if copied.Features() != firstCollection || context.Features() != secondCollection {
		t.Fatal("context copy did not retain its feature collection")
	}
}

func TestDefaultHttpContextAdaptersShareStateAcrossCopies(t *testing.T) {
	firstCollection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](firstCollection)
	request := context.Request()
	response := context.Response()
	connection := context.Connection()
	if request == nil || response == nil || connection == nil {
		t.Fatal("initialized context returned nil adapters")
	}
	if request != context.Request() || response != context.Response() || connection != context.Connection() {
		t.Fatal("context adapters were not stable within the same state")
	}
	if response.Request() != request {
		t.Fatal("response did not reference the context request adapter")
	}

	copied := *context
	if copied.Request() != request || copied.Response() != response || copied.Connection() != connection {
		t.Fatal("context copy did not share adapter state")
	}

	secondCollection := core.New[*features.FeatureCollection]()
	context.Ctor_(secondCollection)
	if copied.Request() != request || copied.Response() != response || copied.Connection() != connection {
		t.Fatal("reinitializing context mutated the copied state")
	}
	if copied.Response().Request() != request {
		t.Fatal("copied response no longer referenced the copied request")
	}
	if context.Request() == request || context.Response() == response || context.Connection() == connection {
		t.Fatal("reinitialized context reused adapters from the previous state")
	}
	if copied.Features() != firstCollection || context.Features() != secondCollection {
		t.Fatal("reinitialized context mixed feature collections between states")
	}
}

func TestDefaultHttpContextZeroValueAdaptersAreNil(t *testing.T) {
	var context DefaultHttpContext
	if context.Request() != nil || context.Response() != nil || context.Connection() != nil {
		t.Fatal("zero-value context returned non-nil adapters")
	}
}

type contextTestServiceProvider struct{}

func (t *contextTestServiceProvider) GetService(core.Type) any { return nil }
func (t *contextTestServiceProvider) GetRequiredService(core.Type) any {
	return nil
}
func (t *contextTestServiceProvider) CreateScope() core.IServiceScope { return nil }
func (t *contextTestServiceProvider) CreateInstance(core.Type, ...any) any {
	return nil
}

type contextTestServiceFeature struct {
	value core.IServiceProvider
}

func (t *contextTestServiceFeature) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		return t.value
	}, func(value core.IServiceProvider) {
		t.value = value
	})
}

type contextTestLifetimeFeature struct {
	token *threading.CancellationToken
}

func (t *contextTestLifetimeFeature) RequestAborted() core.Property[*threading.CancellationToken] {
	return core.PropertyFactory(func() *threading.CancellationToken {
		return t.token
	}, func(value *threading.CancellationToken) {
		t.token = value
	})
}

func (t *contextTestLifetimeFeature) Abort() {}

type contextTestSessionFeature struct {
	value session.ISession
}

func (t *contextTestSessionFeature) Session() core.Property[session.ISession] {
	return core.PropertyFactory(func() session.ISession {
		return t.value
	}, func(value session.ISession) {
		t.value = value
	})
}

type contextTestSession struct {
	id string
}

func (t *contextTestSession) IsAvailable() bool { return true }
func (t *contextTestSession) Id() string        { return t.id }
func (t *contextTestSession) Keys() []string    { return nil }
func (t *contextTestSession) LoadAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}
func (t *contextTestSession) CommitAsync(*threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}
func (t *contextTestSession) TryGetValue(string) ([]byte, bool) { return nil, false }
func (t *contextTestSession) Set(string, []byte)                {}
func (t *contextTestSession) Remove(string)                     {}
func (t *contextTestSession) Clear()                            {}
func (t *contextTestSession) GetInt(string) int                 { return 0 }
func (t *contextTestSession) SetInt(string, int)                {}
func (t *contextTestSession) GetString(string) string           { return "" }
func (t *contextTestSession) SetString(string, string)          {}

type contextTestAuthFeature struct {
	principal *security.ClaimsPrincipal
}

func (t *contextTestAuthFeature) User() core.Property[*security.ClaimsPrincipal] {
	return core.PropertyFactory(func() *security.ClaimsPrincipal {
		return t.principal
	}, func(value *security.ClaimsPrincipal) {
		t.principal = value
	})
}

var benchmarkContextPropertySink any
var benchmarkContextSink *DefaultHttpContext

func BenchmarkDefaultHttpContextConstruction(b *testing.B) {
	collection := core.New[*features.FeatureCollection]()
	b.Run("reflection", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkContextSink = core.New[*DefaultHttpContext](collection)
		}
	})
	b.Run("direct", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			context := &DefaultHttpContext{}
			context.Ctor_(collection)
			benchmarkContextSink = context
		}
	})
}

func BenchmarkDefaultHttpContextPrebuiltProperties(b *testing.B) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultHttpContext](collection)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkContextPropertySink = context.RequestServices()
		benchmarkContextPropertySink = context.RequestAborted()
		benchmarkContextPropertySink = context.Session()
		benchmarkContextPropertySink = context.User()
	}
}
