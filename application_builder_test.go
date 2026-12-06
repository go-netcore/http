package http

import (
	"errors"
	"strings"
	"sync"
	"testing"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
)

func newBuilderTestApp(t *testing.T) *ApplicationBuilder {
	t.Helper()
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
	app := core.New[*ApplicationBuilder](services.BuildServiceProvider(nil))
	return app
}

func newBuilderTestContext(path string) *builderTestContext {
	collection := core.New[*features.FeatureCollection]()
	request := &builderTestRequest{path: path}
	response := &builderTestResponse{}
	features.Set[features.IHttpRequestFeature](&builderTestRequestFeature{path: path}, collection)
	return &builderTestContext{request: request, response: response, features: collection}
}

func TestApplicationBuilderBuildDoesNotMutateComponents(t *testing.T) {
	app := newBuilderTestApp(t)
	var mu sync.Mutex
	calls := 0
	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
		return func(context abshttp.IHttpContext) threading.Task {
			mu.Lock()
			calls++
			mu.Unlock()
			return next(context)
		}
	})

	first := app.Build()
	second := app.Build()
	first(newBuilderTestContext("/")).Wait()
	second(newBuilderTestContext("/")).Wait()

	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 2 {
		t.Fatalf("middleware calls = %d, want 2 (one per request, not duplicated by Build)", got)
	}
}

func TestApplicationBuilderPropertiesAreSnapshots(t *testing.T) {
	app := newBuilderTestApp(t)
	app.SetProperty("mode", "production")
	snapshot := app.Properties()
	snapshot["mode"] = "mutated"
	delete(snapshot, "mode")

	value, ok := app.GetProperty("mode")
	if !ok || value != "production" {
		t.Fatalf("GetProperty(mode) = %v, %v, want production", value, ok)
	}
	if got := app.Properties()["mode"]; got != "production" {
		t.Fatalf("Properties()[mode] = %v, want production", got)
	}
	if _, ok := app.Properties()[applicationServices]; ok {
		t.Fatal("Properties exposed internal application services")
	}
	if _, ok := app.Properties()[serverFeatures]; ok {
		t.Fatal("Properties exposed internal server features")
	}
}

func TestApplicationBuilderRejectsReservedProperties(t *testing.T) {
	app := newBuilderTestApp(t)
	for _, key := range []string{applicationServices, serverFeatures} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("SetProperty(%q) did not panic", key)
				}
			}()
			app.SetProperty(key, "invalid")
		}()
		if _, ok := app.GetProperty(key); ok {
			t.Fatalf("GetProperty(%q) exposed a reserved property", key)
		}
	}
}

func TestApplicationBuilderPropertiesConcurrentBuild(t *testing.T) {
	app := newBuilderTestApp(t)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			app.SetProperty("probe", i)
			_ = app.Properties()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			_ = app.Build()
		}
	}()
	wg.Wait()
}

func TestApplicationBuilderFallbackPropagatesResponseError(t *testing.T) {
	app := newBuilderTestApp(t)
	expected := errors.New("start failed")
	ctx := newBuilderTestContext("/")
	ctx.response.startErr = expected

	task := app.build(false)(ctx)
	task.Wait()
	failed, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("fallback task does not expose errors")
	}
	if err := failed.Error(); !errors.Is(err, expected) {
		t.Fatalf("fallback error = %v, want %v", err, expected)
	}
}

func TestApplicationBuilderBuildPropagatesResponseError(t *testing.T) {
	app := newBuilderTestApp(t)
	expected := errors.New("complete failed")
	ctx := newBuilderTestContext("/")
	ctx.response.completeErr = expected

	task := app.Build()(ctx)
	task.Wait()
	failed, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("pipeline task does not expose errors")
	}
	if err := failed.Error(); !errors.Is(err, expected) {
		t.Fatalf("pipeline error = %v, want %v", err, expected)
	}
}

func TestApplicationBuilderMiddlewareOrderAndShortCircuit(t *testing.T) {
	app := newBuilderTestApp(t)
	order := make([]string, 0, 3)
	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
		return func(context abshttp.IHttpContext) threading.Task {
			order = append(order, "use")
			return next(context)
		}
	})
	app.UseAsync(func(context abshttp.IHttpContext, next abshttp.RequestHandler) threading.Task {
		order = append(order, "async")
		return next(context)
	})
	app.Run(func(context abshttp.IHttpContext) threading.Task {
		order = append(order, "run")
		return threading.CompletedTask()
	})

	app.Build()(newBuilderTestContext("/")).Wait()
	if strings.Join(order, ",") != "use,async,run" {
		t.Fatalf("middleware order = %v", order)
	}
}

func TestApplicationBuilderConstructsConvergenceMiddlewareAtBuildTime(t *testing.T) {
	app := newBuilderTestApp(t)
	constructed := 0
	executed := 0
	app.Use(func(next abshttp.RequestHandler) abshttp.RequestHandler {
		constructed++
		return func(context abshttp.IHttpContext) threading.Task {
			executed++
			return next(context)
		}
	})

	handler := app.Build()
	if constructed != 1 {
		t.Fatalf("middleware constructed %d times at Build, want 1", constructed)
	}
	handler(newBuilderTestContext("/a")).Wait()
	handler(newBuilderTestContext("/b")).Wait()
	if constructed != 1 {
		t.Fatalf("middleware was reconstructed per request: %d", constructed)
	}
	if executed != 2 {
		t.Fatalf("middleware executed %d times, want 2", executed)
	}
}

func TestApplicationBuilderFallbackReturns404(t *testing.T) {
	app := newBuilderTestApp(t)
	ctx := newBuilderTestContext("/missing")
	app.Build()(ctx).Wait()

	if got := ctx.response.StatusCode().Get(); got != 404 {
		t.Fatalf("status = %d, want 404", got)
	}
	started, completed := ctx.response.Counts()
	if started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestApplicationBuilderMapMatchesOnlyCompleteSegments(t *testing.T) {
	app := newBuilderTestApp(t)
	matched := 0
	fallback := 0
	app.Map("/api", func(branch abshttp.IApplicationBuilder) {
		branch.Run(func(abshttp.IHttpContext) threading.Task {
			matched++
			return threading.CompletedTask()
		})
	})
	app.Run(func(abshttp.IHttpContext) threading.Task {
		fallback++
		return threading.CompletedTask()
	})
	handler := app.Build()

	handler(newBuilderTestContext("/api/users")).Wait()
	handler(newBuilderTestContext("/apix")).Wait()
	handler(newBuilderTestContext("/api")).Wait()
	if matched != 2 || fallback != 1 {
		t.Fatalf("matched/fallback = %d/%d, want 2/1", matched, fallback)
	}
}

func TestApplicationBuilderMapIsLiteralAndRestoresPath(t *testing.T) {
	app := newBuilderTestApp(t)
	var branchPath, branchBase string
	app.Map("/api.(v1)", func(branch abshttp.IApplicationBuilder) {
		branch.Run(func(context abshttp.IHttpContext) threading.Task {
			branchPath = context.Request().Path().Get()
			branchBase = context.Request().PathBase().Get()
			return threading.CompletedTask()
		})
	})
	ctx := newBuilderTestContext("/api.(v1)/users")
	app.Build()(ctx).Wait()

	if branchPath != "/users" || branchBase != "/api.(v1)" {
		t.Fatalf("branch path/base = %q/%q", branchPath, branchBase)
	}
	if got := ctx.request.Path().Get(); got != "/api.(v1)/users" {
		t.Fatalf("restored path = %q", got)
	}
	if got := ctx.request.PathBase().Get(); got != "" {
		t.Fatalf("restored path base = %q", got)
	}
}

func TestApplicationBuilderNestedMapUsesPathBase(t *testing.T) {
	app := newBuilderTestApp(t)
	var branchPath, branchBase string
	app.Map("/api", func(branch abshttp.IApplicationBuilder) {
		branch.Map("/v1", func(inner abshttp.IApplicationBuilder) {
			inner.Run(func(context abshttp.IHttpContext) threading.Task {
				branchPath = context.Request().Path().Get()
				branchBase = context.Request().PathBase().Get()
				return threading.CompletedTask()
			})
		})
	})
	app.Build()(newBuilderTestContext("/api/v1/users")).Wait()
	if branchPath != "/users" || branchBase != "/api/v1" {
		t.Fatalf("nested branch path/base = %q/%q", branchPath, branchBase)
	}
}

func TestApplicationBuilderMapSkipsConnectionContextWithoutRequestFeature(t *testing.T) {
	app := newBuilderTestApp(t)
	matched := false
	fallback := false
	app.Map("/debug/pprof", func(branch abshttp.IApplicationBuilder) {
		branch.Run(func(abshttp.IHttpContext) threading.Task {
			matched = true
			return threading.CompletedTask()
		})
	})
	app.Run(func(abshttp.IHttpContext) threading.Task {
		fallback = true
		return threading.CompletedTask()
	})

	collection := core.New[*features.FeatureCollection]()
	context := &builderTestContext{
		request:  &builderTestRequest{path: "/debug/pprof"},
		response: &builderTestResponse{},
		features: collection,
	}
	app.Build()(context).Wait()
	if matched {
		t.Fatal("Map matched a connection-level context without an HTTP request feature")
	}
	if !fallback {
		t.Fatal("Map did not pass the connection-level context to next")
	}
}

func TestApplicationBuilderMapWhenSkipsConnectionContextWithoutRequestFeature(t *testing.T) {
	app := newBuilderTestApp(t)
	predicateCalled := false
	branchCalled := false
	fallback := false
	app.MapWhen(func(abshttp.IHttpContext) bool {
		predicateCalled = true
		return true
	}, func(branch abshttp.IApplicationBuilder) {
		branch.Run(func(abshttp.IHttpContext) threading.Task {
			branchCalled = true
			return threading.CompletedTask()
		})
	})
	app.Run(func(abshttp.IHttpContext) threading.Task {
		fallback = true
		return threading.CompletedTask()
	})

	collection := core.New[*features.FeatureCollection]()
	context := &builderTestContext{
		request:  &builderTestRequest{path: "/debug/pprof"},
		response: &builderTestResponse{},
		features: collection,
	}
	app.Build()(context).Wait()
	if predicateCalled {
		t.Fatal("MapWhen predicate ran for a connection-level context without an HTTP request feature")
	}
	if branchCalled {
		t.Fatal("MapWhen entered its branch for a connection-level context without an HTTP request feature")
	}
	if !fallback {
		t.Fatal("MapWhen did not pass the connection-level context to next")
	}
}

type builderTestRequest struct {
	abshttp.IHttpRequest
	path     string
	pathBase string
}

type builderTestRequestFeature struct {
	features.IHttpRequestFeature
	path     string
	pathBase string
}

func (t *builderTestRequestFeature) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.path }, func(value string) { t.path = value })
}

func (t *builderTestRequestFeature) PathBase() core.Property[string] {
	return core.PropertyFactory(func() string { return t.pathBase }, func(value string) { t.pathBase = value })
}

func (t *builderTestRequest) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.path }, func(value string) { t.path = value })
}

func (t *builderTestRequest) PathBase() core.Property[string] {
	return core.PropertyFactory(func() string { return t.pathBase }, func(value string) { t.pathBase = value })
}

type builderTestResponse struct {
	abshttp.IHttpResponse
	mu          sync.Mutex
	status      int
	started     bool
	startedN    int
	completeN   int
	startErr    error
	completeErr error
}

func (t *builderTestResponse) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *builderTestResponse) HasStarted() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.started
}
func (t *builderTestResponse) StartAsync(*threading.CancellationToken) threading.Task {
	t.mu.Lock()
	t.started = true
	t.startedN++
	startErr := t.startErr
	t.mu.Unlock()
	if startErr != nil {
		return threading.RunTaskWithError(func(...any) error { return startErr }, nil)
	}
	return threading.CompletedTask()
}
func (t *builderTestResponse) CompleteAsync() threading.Task {
	t.mu.Lock()
	t.started = true
	t.completeN++
	completeErr := t.completeErr
	t.mu.Unlock()
	if completeErr != nil {
		return threading.RunTaskWithError(func(...any) error { return completeErr }, nil)
	}
	return threading.CompletedTask()
}
func (t *builderTestResponse) Counts() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.startedN, t.completeN
}

type builderTestContext struct {
	IHttpContext
	request  *builderTestRequest
	response *builderTestResponse
	features features.IFeatureCollection
}

func (t *builderTestContext) Request() abshttp.IHttpRequest   { return t.request }
func (t *builderTestContext) Response() abshttp.IHttpResponse { return t.response }
func (t *builderTestContext) Features() features.IFeatureCollection {
	return t.features
}
