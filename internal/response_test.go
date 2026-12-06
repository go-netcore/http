package internal

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

func newTestResponse(t *testing.T) (*DefaultHttpResponse, *fakeResponseBodyFeature, *fakeResponseFeature) {
	t.Helper()
	collection := core.New[*features.FeatureCollection]()
	responseFeature := newFakeResponseFeature()
	bodyFeature := &fakeResponseBodyFeature{}
	collection.Set(core.TypeOf[features.IHttpResponseFeature](), responseFeature)
	collection.Set(core.TypeOf[features.IHttpResponseBodyFeature](), bodyFeature)
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)
	return response, bodyFeature, responseFeature
}

func TestResponseCallbacksAreOrderedAndFireOnce(t *testing.T) {
	response, body, _ := newTestResponse(t)
	var mu sync.Mutex
	order := make([]string, 0, 2)
	response.OnStarting(func(any) threading.Task {
		mu.Lock()
		order = append(order, "first")
		mu.Unlock()
		return threading.CompletedTask()
	}, nil)
	response.OnStarting(func(any) threading.Task {
		mu.Lock()
		order = append(order, "second")
		mu.Unlock()
		return threading.CompletedTask()
	}, nil)

	response.StartAsync(nil).Wait()
	response.StartAsync(nil).Wait()

	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	if strings.Join(got, ",") != "second,first" {
		t.Fatalf("OnStarting order = %v, want [second first]", got)
	}
	started, _ := body.Counts()
	if started != 1 {
		t.Fatalf("response started %d times, want 1", started)
	}
}

func TestResponseOnCompletedIsOrderedAndFireOnce(t *testing.T) {
	response, body, _ := newTestResponse(t)
	var mu sync.Mutex
	order := make([]string, 0, 2)
	response.OnCompleted(func(any) threading.Task {
		mu.Lock()
		order = append(order, "first")
		mu.Unlock()
		return threading.CompletedTask()
	}, nil)
	response.OnCompleted(func(any) threading.Task {
		mu.Lock()
		order = append(order, "second")
		mu.Unlock()
		return threading.CompletedTask()
	}, nil)

	response.CompleteAsync().Wait()
	response.CompleteAsync().Wait()

	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	if strings.Join(got, ",") != "second,first" {
		t.Fatalf("OnCompleted order = %v, want [second first]", got)
	}
	_, completed := body.Counts()
	if completed != 1 {
		t.Fatalf("response completed %d times, want 1", completed)
	}
}

func TestResponseCallbackRegistrationAfterStartFails(t *testing.T) {
	response, _, _ := newTestResponse(t)
	response.StartAsync(nil).Wait()
	defer func() {
		if recover() == nil {
			t.Fatal("OnStarting after response start did not panic")
		}
	}()
	response.OnStarting(func(any) threading.Task { return threading.CompletedTask() }, nil)
}

func TestResponseWriteAsyncSetsContentTypeAndCompletes(t *testing.T) {
	response, body, _ := newTestResponse(t)
	task := response.WriteAsync("hello", "text/plain", "utf-8", nil)
	task.Wait()

	if got := response.Headers().Get(header.ContentType); got != "text/plain; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	if got := body.Body(); got != "hello" {
		t.Fatalf("body = %q, want hello", got)
	}
	if task.IsCanceled() {
		t.Fatal("WriteAsync task was canceled")
	}
	started, completed := body.Counts()
	if started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
	if got := strings.Join(body.Events(), ","); got != "start,write,complete" {
		t.Fatalf("response events = %q, want start,write,complete", got)
	}
}

func TestResponseStartCallbacksRunBeforeBodyStart(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnStarting(func(any) threading.Task {
		body.mu.Lock()
		body.events = append(body.events, "callback")
		body.mu.Unlock()
		return threading.CompletedTask()
	}, nil)

	response.StartAsync(nil).Wait()

	if got := strings.Join(body.Events(), ","); got != "callback,start" {
		t.Fatalf("response events = %q, want callback,start", got)
	}
}

func TestResponseCompletedCallbacksRunAfterBodyComplete(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnCompleted(func(any) threading.Task {
		body.mu.Lock()
		body.events = append(body.events, "callback")
		body.mu.Unlock()
		return threading.CompletedTask()
	}, nil)

	response.CompleteAsync().Wait()

	if got := strings.Join(body.Events(), ","); got != "start,complete,callback" {
		t.Fatalf("response events = %q, want start,complete,callback", got)
	}
}

func TestResponseWriteAsyncDoesNotDuplicateCharset(t *testing.T) {
	response, _, _ := newTestResponse(t)
	response.WriteAsync("hello", "text/plain; charset=utf-8", "utf-8", nil).Wait()
	if got := response.Headers().Get(header.ContentType); got != "text/plain; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
}

func TestResponseWriteAsyncPropagatesWriteErrorAndCompletes(t *testing.T) {
	response, body, _ := newTestResponse(t)
	expected := errors.New("write failed")
	body.writeErr = expected

	task := response.WriteAsync("hello", "text/plain", "utf-8", nil)
	task.Wait()

	if !task.IsCanceled() {
		t.Fatal("WriteAsync task should be canceled when the body write fails")
	}
	withError, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("WriteAsync task does not expose its error")
	}
	if err := withError.Error(); !errors.Is(err, expected) {
		t.Fatalf("Error() = %v, want %v", err, expected)
	}
	started, completed := body.Counts()
	if started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestResponseMissingBodyFeatureHasActionablePanic(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)
	defer func() {
		value := recover()
		if value == nil || !strings.Contains(value.(string), "IHttpResponseBodyFeature") {
			t.Fatalf("panic = %v, want IHttpResponseBodyFeature diagnosis", value)
		}
	}()
	response.StartAsync(nil)
}

func TestResponseCallbackRegistrationIsRaceFree(t *testing.T) {
	response, _, _ := newTestResponse(t)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response.OnStarting(func(any) threading.Task { return threading.CompletedTask() }, nil)
			response.OnCompleted(func(any) threading.Task { return threading.CompletedTask() }, nil)
		}()
	}
	wg.Wait()
	response.StartAsync(nil).Wait()
	response.CompleteAsync().Wait()
}
