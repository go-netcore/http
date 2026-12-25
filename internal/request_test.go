package internal

import (
	"strings"
	"testing"
	"time"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

func newTestRequest(path, body string) *DefaultHttpRequest {
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpRequestFeature](), newFakeRequestFeature(path, body))
	request := core.New[*DefaultHttpRequest](collection)
	return request
}

func TestRequestBodyIsLazyAndStable(t *testing.T) {
	request := newTestRequest("/", "abcdef")
	first := request.Body().Get()
	second := request.Body().Get()
	if first == nil || first != second {
		t.Fatal("Body() did not return one stable reader")
	}
	value, err := first.ReadToEnd()
	if err != nil || string(value) != "abcdef" {
		t.Fatalf("body = %q, %v", value, err)
	}
}

func TestRequestEnableBodyBuffingAllowsRepeatedReads(t *testing.T) {
	request := newTestRequest("/", "abcdef")
	request.EnableBodyBuffing()
	body := request.Body().Get()
	if !body.Seekable() {
		t.Fatal("buffered request body is not seekable")
	}
	first, err := body.ReadToEnd()
	if err != nil || string(first) != "abcdef" {
		t.Fatalf("first read = %q, %v", first, err)
	}
	body.Seek()
	second, err := body.ReadToEnd()
	if err != nil || string(second) != "abcdef" {
		t.Fatalf("second read = %q, %v", second, err)
	}
}

func TestRequestHasFormContentTypeWithParameters(t *testing.T) {
	request := newTestRequest("/", "")
	request.Headers().Set(header.ContentType, "application/x-www-form-urlencoded; charset=utf-8")
	if !request.HasFormContentType() {
		t.Fatal("form content type with parameters was not recognized")
	}
	request.Headers().Set(header.ContentType, "application/json")
	if request.HasFormContentType() {
		t.Fatal("application/json was treated as form content")
	}
}

func TestRequestParseFormAsync(t *testing.T) {
	request := newTestRequest("/form", "a=1&b=2")
	feature := request.feature().(*fakeRequestFeature)
	feature.methodValue = methods.Post()
	feature.headers.Set(header.ContentType, "application/x-www-form-urlencoded")
	feature.urlValue.RawQuery = "q=3"

	values := request.ParseFormAsync(nil).Result()
	if values == nil {
		t.Fatal("ParseFormAsync returned nil")
	}
	if got, ok := values.TryGet("a"); !ok || len(got) != 1 || got[0] != "1" {
		t.Fatalf("form a = %v, %v", got, ok)
	}
	if got, ok := values.TryGet("q"); !ok || len(got) != 1 || got[0] != "3" {
		t.Fatalf("form q = %v, %v", got, ok)
	}
	repeated := request.ParseFormAsync(nil).Result()
	if repeated != values {
		t.Fatal("ParseFormAsync recreated form values instead of returning the cached task")
	}
}

func TestRequestParseFormAsyncSurfacesParseErrorThroughLastError(t *testing.T) {
	request := newTestRequest("/form?bad=%zz", "")
	feature := request.feature().(*fakeRequestFeature)
	feature.methodValue = methods.Get()

	values := request.ParseFormAsync(nil).Result()
	if values == nil {
		t.Fatal("ParseFormAsync returned nil values")
	}
	if err := values.LastError(); err == nil || !strings.Contains(err.Error(), "parse form query") {
		t.Fatalf("LastError() = %v, want query parse error", err)
	}
}

func TestRequestParseFormAsyncCanceledFirstCallDoesNotPoisonCache(t *testing.T) {
	request := newTestRequest("/form?q=3", "")
	feature := request.feature().(*fakeRequestFeature)
	feature.methodValue = methods.Get()

	source := threading.NewCancellationTokenSource()
	source.Cancel()
	if values := request.ParseFormAsync(source.Token()).Result(); values != nil {
		t.Fatal("canceled first call returned cached form values")
	}

	values := request.ParseFormAsync(nil).Result()
	if values == nil {
		t.Fatal("valid call after canceled first call returned nil")
	}
	if got, ok := values.TryGet("q"); !ok || len(got) != 1 || got[0] != "3" {
		t.Fatalf("form q = %v, %v, want [3]", got, ok)
	}
}

func TestRequestParseFormAsyncCompletesWhileWorkerBusy(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	occupied := threading.RunTaskF11(func(int) int {
		close(started)
		<-release
		return 0
	}, nil, 0)
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("could not occupy the global worker")
	}

	request := newTestRequest("/form", "a=1")
	feature := request.feature().(*fakeRequestFeature)
	feature.methodValue = methods.Post()
	feature.headers.Set(header.ContentType, "application/x-www-form-urlencoded")
	task := request.ParseFormAsync(nil)
	select {
	case <-task.AsyncWaitHandle().WaitOne(2000):
	case <-time.After(2 * time.Second):
		close(release)
		occupied.Wait()
		t.Fatal("ParseFormAsync did not complete")
	}
	close(release)
	occupied.Wait()
	values := task.Result()
	if values == nil {
		t.Fatal("ParseFormAsync returned nil values")
	}
	if got, ok := values.TryGet("a"); !ok || len(got) != 1 || got[0] != "1" {
		t.Fatalf("form a = %v, %v", got, ok)
	}
}

func TestRequestPrebuiltPropertiesAreStableAndMutable(t *testing.T) {
	request := newTestRequest("/", "abcdef")
	contentLength := request.ContentLength()
	body := request.Body()
	form := request.Form()
	isHttps := request.IsHttps()
	if contentLength != request.ContentLength() ||
		body != request.Body() ||
		form != request.Form() ||
		isHttps != request.IsHttps() {
		t.Fatal("request properties were not prebuilt")
	}

	contentLength.Set(42)
	if got := request.ContentLength().Get(); got != 42 {
		t.Fatalf("ContentLength.Get() = %d, want 42", got)
	}
	if got := request.Headers().ContentLength(); got != 42 {
		t.Fatalf("headers content length = %d, want 42", got)
	}

	isHttps.Set(true)
	if got := request.Scheme().Get(); got != "https" {
		t.Fatalf("scheme after IsHttps.Set(true) = %q, want https", got)
	}
	if !request.IsHttps().Get() {
		t.Fatal("IsHttps.Get() = false, want true")
	}
	isHttps.Set(false)
	if got := request.Scheme().Get(); got != "http" {
		t.Fatalf("scheme after IsHttps.Set(false) = %q, want http", got)
	}

	feature := request.feature().(*fakeRequestFeature)
	feature.methodValue = methods.Post()
	feature.headers.Set(header.ContentType, "application/x-www-form-urlencoded")
	values := request.ParseFormAsync(nil).Result()
	if values == nil {
		t.Fatal("ParseFormAsync returned nil")
	}
	if got := request.Form().Get(); got != values {
		t.Fatalf("Form.Get() = %v, want cached values %v", got, values)
	}
}

func TestRequestContentLengthUsesStrictParsingAndChunkedState(t *testing.T) {
	request := newTestRequest("/", "")
	feature := request.feature().(*fakeRequestFeature)

	if got := request.ContentLength().Get(); got != 0 {
		t.Fatalf("absent ContentLength = %d, want 0", got)
	}

	feature.headers.Set(header.ContentLength, " +5 ")
	if got := request.ContentLength().Get(); got != 0 {
		t.Fatalf("signed ContentLength = %d, want 0", got)
	}

	feature.headers.Del(header.ContentLength)
	feature.headers.Add(header.ContentLength, "42")
	feature.headers.Add(header.ContentLength, "042")
	if got := request.ContentLength().Get(); got != 42 {
		t.Fatalf("equivalent repeated ContentLength = %d, want 42", got)
	}

	feature.headers.Del(header.ContentLength)
	feature.headers.Add(header.ContentLength, "42")
	feature.headers.Add(header.ContentLength, "43")
	if got := request.ContentLength().Get(); got != 0 {
		t.Fatalf("conflicting ContentLength = %d, want 0", got)
	}

	feature.headers.Set(header.ContentLength, "42")
	feature.chunked = true
	if got := request.ContentLength().Get(); got != -1 {
		t.Fatalf("chunked ContentLength = %d, want -1", got)
	}
}
