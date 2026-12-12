package internal

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestResponseMissingBodyFeatureReturnsActionableFailure(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)
	task := response.StartAsync(nil)
	task.Wait()
	err := threading.TaskErrorOf(task)
	if err == nil || !strings.Contains(err.Error(), "IHttpResponseBodyFeature") {
		t.Fatalf("error = %v, want IHttpResponseBodyFeature diagnosis", err)
	}
}

func TestResponseCompleteMissingBodyFeatureReturnsActionableFailure(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)
	task := response.CompleteAsync()
	task.Wait()
	err := threading.TaskErrorOf(task)
	if err == nil || !strings.Contains(err.Error(), "IHttpResponseBodyFeature") {
		t.Fatalf("error = %v, want IHttpResponseBodyFeature diagnosis", err)
	}
}

func TestResponseStartCanceledTokenReturnsFailureWithoutStartingBody(t *testing.T) {
	response, body, _ := newTestResponse(t)
	source := threading.NewCancellationTokenSource()
	source.Cancel()

	task := response.StartAsync(source.Token())
	task.Wait()
	if err := threading.TaskErrorOf(task); err == nil || !strings.Contains(err.Error(), "task was canceled") {
		t.Fatalf("StartAsync error = %v, want cancellation", err)
	}
	started, completed := body.Counts()
	if started != 0 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 0/0", started, completed)
	}
	response._mu.Lock()
	state := response._state
	response._mu.Unlock()
	if state != responseFailed {
		t.Fatalf("state = %d after canceled start, want responseFailed", state)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("OnStarting after canceled StartAsync did not panic")
			}
		}()
		response.OnStarting(func(any) threading.Task { return threading.CompletedTask() }, nil)
	}()
}

func TestResponseCompleteAfterCanceledStartAbortsWithoutCompletingBody(t *testing.T) {
	response, body, _ := newTestResponse(t)
	source := threading.NewCancellationTokenSource()
	source.Cancel()

	start := response.StartAsync(source.Token())
	start.Wait()
	if !isResponseCanceled(threading.TaskErrorOf(start)) {
		t.Fatalf("StartAsync error = %v, want canceled response error", threading.TaskErrorOf(start))
	}

	complete := response.CompleteAsync()
	complete.Wait()
	if !isResponseCanceled(threading.TaskErrorOf(complete)) {
		t.Fatalf("CompleteAsync error = %v, want canceled response error", threading.TaskErrorOf(complete))
	}
	started, completed := body.Counts()
	if started != 0 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 0/0", started, completed)
	}
	if aborts := body.AbortCount(); aborts != 1 {
		t.Fatalf("abort count = %d, want 1", aborts)
	}
}

func TestResponseWriteAsyncCanceledDuringStartingDoesNotCompleteBody(t *testing.T) {
	response, body, _ := newTestResponse(t)
	source := threading.NewCancellationTokenSource()
	response.OnStarting(func(any) threading.Task {
		source.Cancel()
		return threading.CompletedTask()
	}, nil)

	task := response.WriteAsync("hello", "text/plain", "utf-8", source.Token())
	task.Wait()
	if !isResponseCanceled(threading.TaskErrorOf(task)) {
		t.Fatalf("WriteAsync error = %v, want canceled response error", threading.TaskErrorOf(task))
	}
	started, completed := body.Counts()
	if started != 0 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 0/0", started, completed)
	}
	if aborts := body.AbortCount(); aborts != 1 {
		t.Fatalf("abort count = %d, want 1", aborts)
	}
	if got := body.Body(); got != "" {
		t.Fatalf("body = %q, want empty", got)
	}
}

func TestResponseWriteAsyncAlreadyCanceledAbortsWithoutStartingBody(t *testing.T) {
	response, body, _ := newTestResponse(t)
	source := threading.NewCancellationTokenSource()
	source.Cancel()

	task := response.WriteAsync("hello", "text/plain", "utf-8", source.Token())
	task.Wait()
	if !isResponseCanceled(threading.TaskErrorOf(task)) {
		t.Fatalf("WriteAsync error = %v, want canceled response error", threading.TaskErrorOf(task))
	}
	started, completed := body.Counts()
	if started != 0 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 0/0", started, completed)
	}
	if aborts := body.AbortCount(); aborts != 1 {
		t.Fatalf("abort count = %d, want 1", aborts)
	}
}

func TestResponseCanceledStartStillRunsCompletedCallbacks(t *testing.T) {
	response, _, _ := newTestResponse(t)
	source := threading.NewCancellationTokenSource()
	source.Cancel()
	var mu sync.Mutex
	completedCallbacks := 0
	response.OnCompleted(func(any) threading.Task {
		mu.Lock()
		completedCallbacks++
		mu.Unlock()
		return threading.CompletedTask()
	}, nil)

	response.StartAsync(source.Token()).Wait()
	response.CompleteAsync().Wait()

	mu.Lock()
	got := completedCallbacks
	mu.Unlock()
	if got != 1 {
		t.Fatalf("OnCompleted callbacks = %d, want 1", got)
	}
}

func TestResponseStartingCallbackCanReenterStart(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnStarting(func(any) threading.Task {
		task := response.StartAsync(nil)
		if task == nil {
			t.Error("reentrant StartAsync returned nil")
		}
		return task
	}, nil)

	waitResponseOperation(t, response.StartAsync(nil), "OnStarting -> StartAsync")
	if started, completed := body.Counts(); started != 1 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 1/0", started, completed)
	}
}

func TestResponseStartingCallbackCanReenterComplete(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnStarting(func(any) threading.Task {
		task := response.CompleteAsync()
		if task == nil {
			t.Error("reentrant CompleteAsync returned nil")
		}
		return task
	}, nil)

	waitResponseOperation(t, response.StartAsync(nil), "OnStarting -> CompleteAsync")
	waitResponseOperation(t, response.CompleteAsync(), "CompleteAsync after OnStarting")
	if started, completed := body.Counts(); started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestResponseCompletedCallbackCanReenterComplete(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnCompleted(func(any) threading.Task {
		task := response.CompleteAsync()
		if task == nil {
			t.Error("reentrant CompleteAsync returned nil")
		}
		return task
	}, nil)

	waitResponseOperation(t, response.CompleteAsync(), "OnCompleted -> CompleteAsync")
	if started, completed := body.Counts(); started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestResponseCompletedCallbackCanReenterStart(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnCompleted(func(any) threading.Task {
		task := response.StartAsync(nil)
		if task == nil {
			t.Error("reentrant StartAsync returned nil")
		}
		return task
	}, nil)

	waitResponseOperation(t, response.CompleteAsync(), "OnCompleted -> StartAsync")
	if started, completed := body.Counts(); started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestResponseCompleteWithStartingCallbackCanReenterComplete(t *testing.T) {
	response, body, _ := newTestResponse(t)
	response.OnStarting(func(any) threading.Task {
		task := response.CompleteAsync()
		if task == nil {
			t.Error("reentrant CompleteAsync returned nil")
		}
		return task
	}, nil)

	waitResponseOperation(t, response.CompleteAsync(), "CompleteAsync -> OnStarting -> CompleteAsync")
	if started, completed := body.Counts(); started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func waitResponseOperation(t *testing.T, task threading.Task, operation string) {
	t.Helper()
	if task == nil {
		t.Fatalf("%s returned nil task", operation)
	}
	done := make(chan struct{})
	go func() {
		task.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s deadlocked", operation)
	}
}

func TestResponseStartCallbackFailureIsNotOverwritten(t *testing.T) {
	response, body, _ := newTestResponse(t)
	expected := errors.New("starting callback failed")
	response.OnStarting(func(any) threading.Task {
		return threading.FromError(expected)
	}, nil)

	task := response.StartAsync(nil)
	task.Wait()
	if err := threading.TaskErrorOf(task); !errors.Is(err, expected) {
		t.Fatalf("StartAsync error = %v, want %v", err, expected)
	}
	started, _ := body.Counts()
	if started != 0 {
		t.Fatalf("body started %d times after callback failure, want 0", started)
	}
	if status := response.StatusCode().Get(); status != 500 {
		t.Fatalf("status = %d after callback failure, want 500", status)
	}
}

func TestResponseStartBodyFailureIsNotOverwritten(t *testing.T) {
	response, body, _ := newTestResponse(t)
	expected := errors.New("body start failed")
	body.startErr = expected

	task := response.StartAsync(nil)
	task.Wait()
	if err := threading.TaskErrorOf(task); !errors.Is(err, expected) {
		t.Fatalf("StartAsync error = %v, want %v", err, expected)
	}
	if repeated := response.StartAsync(nil); !errors.Is(threading.TaskErrorOf(repeated), expected) {
		t.Fatalf("repeated StartAsync error = %v, want cached %v", threading.TaskErrorOf(repeated), expected)
	}
	started, _ := body.Counts()
	if started != 0 {
		t.Fatalf("body started %d times after start failure, want 0", started)
	}
}

func TestResponseCompleteBodyFailureIsNotOverwritten(t *testing.T) {
	response, body, _ := newTestResponse(t)
	expected := errors.New("body complete failed")
	body.completeErr = expected

	task := response.CompleteAsync()
	task.Wait()
	if err := threading.TaskErrorOf(task); !errors.Is(err, expected) {
		t.Fatalf("CompleteAsync error = %v, want %v", err, expected)
	}
	if repeated := response.CompleteAsync(); !errors.Is(threading.TaskErrorOf(repeated), expected) {
		t.Fatalf("repeated CompleteAsync error = %v, want cached %v", threading.TaskErrorOf(repeated), expected)
	}
	started, completed := body.Counts()
	if started != 1 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 1/0", started, completed)
	}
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

func TestResponseConcurrentStartIsIdempotent(t *testing.T) {
	response, body, _ := newTestResponse(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			response.StartAsync(nil).Wait()
		}()
	}
	close(start)
	wg.Wait()

	started, completed := body.Counts()
	if started != 1 || completed != 0 {
		t.Fatalf("started/completed = %d/%d, want 1/0", started, completed)
	}
}

func TestResponseConcurrentCompleteIsIdempotent(t *testing.T) {
	response, body, _ := newTestResponse(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			response.CompleteAsync().Wait()
		}()
	}
	close(start)
	wg.Wait()

	started, completed := body.Counts()
	if started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}

func TestResponseConcurrentStartAndCompleteAreIdempotent(t *testing.T) {
	response, body, _ := newTestResponse(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			response.StartAsync(nil).Wait()
		}()
		go func() {
			defer wg.Done()
			<-start
			response.CompleteAsync().Wait()
		}()
	}
	close(start)
	wg.Wait()

	started, completed := body.Counts()
	if started != 1 || completed != 1 {
		t.Fatalf("started/completed = %d/%d, want 1/1", started, completed)
	}
}
