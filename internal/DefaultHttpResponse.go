// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type responseInterface struct {
	Request    http.IHttpRequest
	Response   features.IHttpResponseFeature
	Body       features.IHttpResponseBodyFeature
	Cookies    features.IHttpResponseCookiesFeature
	BodyWriter http.IBodyWriter
}

type responseState uint8

const (
	responseIdle responseState = iota
	responseStarting
	responseStarted
	responseFailed
	responseCompleting
	responseCompleted
)

type responseCanceledError struct {
	cause error
}

type responseContentLengthProperty struct {
	response *DefaultHttpResponse
}

func (t *responseContentLengthProperty) Get() int64 {
	length, _, err := t.response.Headers().ParseContentLength()
	if err != nil {
		return 0
	}
	return length
}

func (t *responseContentLengthProperty) Set(i int64) {
	t.response.Headers().Set(header.ContentLength, strconv.FormatInt(i, 10))
}

type responseContentTypeProperty struct {
	response *DefaultHttpResponse
}

func (t *responseContentTypeProperty) Get() string {
	return t.response.Headers().Get(header.ContentType)
}

func (t *responseContentTypeProperty) Set(value string) {
	t.response.Headers().Set(header.ContentType, value)
}

func (t *responseCanceledError) Error() string {
	return "task was canceled"
}

func (t *responseCanceledError) Unwrap() error {
	return t.cause
}

func isResponseCanceled(err error) bool {
	if err == nil {
		return false
	}
	var canceled *responseCanceledError
	return errors.As(err, &canceled)
}

type responseBodyAborter interface {
	AbortAsync() threading.Task
}

type DefaultHttpResponse struct {
	_features        features.FeatureReferences[responseInterface]
	_r               http.IHttpRequest
	_mu              sync.Mutex
	_starting        []responseCallback
	_completed       []responseCallback
	_startFired      bool
	_completedFired  bool
	_startTask       threading.Task
	_completeTask    threading.Task
	_startRunning    bool
	_startWait       chan struct{}
	_startResult     threading.Task
	_completeRunning bool
	_completeWait    chan struct{}
	_completeResult  threading.Task
	_state           responseState
	_pContentLength  responseContentLengthProperty
	_pContentType    responseContentTypeProperty
}

func (t *DefaultHttpResponse) Ctor() {
	t._starting = nil
	t._completed = nil
	t._startFired = false
	t._completedFired = false
	t._startTask = nil
	t._completeTask = nil
	t._startRunning = false
	t._startWait = nil
	t._startResult = nil
	t._completeRunning = false
	t._completeWait = nil
	t._completeResult = nil
	t._state = responseIdle
	t._pContentLength.response = t
	t._pContentType.response = t
}

func (t *DefaultHttpResponse) Ctor_(feature features.IFeatureCollection, req http.IHttpRequest) {
	t.Ctor()
	t._features.CtorCollection(feature)
	t._r = req
}

func (t *DefaultHttpResponse) Request() http.IHttpRequest {
	return t._r
}

func (t *DefaultHttpResponse) responseFeature() features.IHttpResponseFeature {
	feature := features.Fetch[responseInterface, features.IHttpResponseFeature, any](&t._features, &t._features.Cache.Response, nil, nil)
	if feature == nil {
		panic("http response feature [IHttpResponseFeature] is not available")
	}
	return feature
}

func (t *DefaultHttpResponse) bodyFeature() features.IHttpResponseBodyFeature {
	feature := features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](&t._features, &t._features.Cache.Body, nil, nil)
	if feature == nil {
		panic("http response body feature [IHttpResponseBodyFeature] is not available")
	}
	return feature
}

func (t *DefaultHttpResponse) HasStarted() bool {
	return t.bodyFeature().HasStarted()
}

func (t *DefaultHttpResponse) StatusCode() core.Property[int] {
	return t.responseFeature().StatusCode()
}

func (t *DefaultHttpResponse) Headers() header.IHeader {
	return t.responseFeature().Headers()
}

func (t *DefaultHttpResponse) WriteBody(p []byte) (int, error) {
	return t.bodyFeature().WriteBody(p)
}

func (t *DefaultHttpResponse) BodyWriter() http.IBodyWriter {
	body := t.bodyFeature()
	writer := features.Fetch(&t._features, &t._features.Cache.BodyWriter, body, func(state features.IHttpResponseBodyFeature) http.IBodyWriter {
		return state.TakeWriter()
	})
	if writer == nil {
		panic("http response body writer is not available")
	}
	return writer
}
func (t *DefaultHttpResponse) Cookies() cookie.IResponseCookies {
	response := t.responseFeature()
	return features.Fetch(&t._features, &t._features.Cache.Cookies, response, func(state features.IHttpResponseFeature) features.IHttpResponseCookiesFeature {
		feature := &DefaultResponseCookieFeature{}
		feature.Ctor_(state)
		return feature
	}).Cookies()
}
func (t *DefaultHttpResponse) Redirect(location string, permanent bool) {
	if permanent {
		t.responseFeature().StatusCode().Set(301)
	} else {
		t.responseFeature().StatusCode().Set(302)
	}
	t.Headers().Set(header.Location, location)
}
func (t *DefaultHttpResponse) ContentLength() core.Property[int64] {
	return &t._pContentLength
}

func (t *DefaultHttpResponse) ContentType() core.Property[string] {
	return &t._pContentType
}

func (t *DefaultHttpResponse) WriteAsync(content, contentType, charset string, cancellationToken *threading.CancellationToken) (r threading.Task) {
	if value := buildContentType(contentType, charset); value != "" {
		t.Headers().Set(header.ContentType, value)
	}

	var err error
	defer func() {
		if recovered := recover(); recovered != nil {
			r = threading.FromError(fmt.Errorf("task panic: %v", recovered))
		}
	}()
	// CompleteAsync 必须在退出前执行，即使 Start/WriteBody 返回错误。
	defer func() {
		complete := t.CompleteAsync()
		complete.Wait()
		if completeErr := responseTaskError(complete); err == nil {
			err = completeErr
		}
		if err != nil {
			r = threading.FromError(err)
			return
		}
		r = threading.CompletedTask()
	}()

	start := t.start(false, cancellationToken)
	start.Wait()
	if err = responseTaskError(start); err != nil {
		return
	}
	if _, err = t.WriteBody([]byte(content)); err != nil {
		err = fmt.Errorf("http write content error: %w", err)
		return
	}
	return
}

func (t *DefaultHttpResponse) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	return t.start(true, cancellationToken)
}

func (t *DefaultHttpResponse) start(flush bool, cancellationToken *threading.CancellationToken) threading.Task {
	t._mu.Lock()
	if t._startTask != nil {
		task := t._startTask
		t._mu.Unlock()
		return task
	}
	if t._startRunning {
		return t.joinStartLocked()
	}

	t._startFired = true
	t._state = responseStarting
	callbacks := append([]responseCallback(nil), t._starting...)
	t._startRunning = true
	t._startResult = nil
	t._mu.Unlock()

	err := t.runStart(flush, cancellationToken, callbacks)
	result := completedResponseTask(err)

	t._mu.Lock()
	t._startResult = result
	t._startRunning = false
	wait := t._startWait
	t._startWait = nil
	t.finishStartLocked(result)
	task := t._startTask
	if task == nil {
		task = result
		t._startTask = task
	}
	if wait != nil {
		close(wait)
	}
	t._mu.Unlock()
	return task
}

func (t *DefaultHttpResponse) joinStartLocked() threading.Task {
	wait := t._startWait
	if wait == nil {
		wait = make(chan struct{})
		t._startWait = wait
	}
	task := threading.NewTaskWithError(func(...any) error {
		<-wait
		t._mu.Lock()
		result := t._startResult
		t._mu.Unlock()
		return responseTaskError(result)
	})
	t._startTask = task
	t._mu.Unlock()
	task.Start(nil)
	return task
}

func (t *DefaultHttpResponse) CompleteAsync() threading.Task {
	t._mu.Lock()
	if t._completeTask != nil {
		task := t._completeTask
		t._mu.Unlock()
		return task
	}
	if t._completeRunning {
		return t.joinCompleteLocked()
	}

	startPending := t._startRunning || t._state == responseStarting
	t._completedFired = true
	t._state = responseCompleting
	callbacks := append([]responseCallback(nil), t._completed...)
	// 启动尚未结束时，完成操作必须异步等待启动任务，否则 OnStarting 中
	// 重入 CompleteAsync 会等待自己。普通完成和完成回调仍然内联执行。
	if startPending {
		task := threading.NewTaskWithError(func(...any) error {
			return t.runComplete(callbacks)
		})
		t._completeTask = task
		t._mu.Unlock()
		threading.WhenCompleted(task, func() { t.finishComplete() })
		task.Start(nil)
		return task
	}

	t._completeRunning = true
	t._completeResult = nil
	t._mu.Unlock()

	err := t.runComplete(callbacks)
	result := completedResponseTask(err)

	t._mu.Lock()
	t._completeResult = result
	t._completeRunning = false
	wait := t._completeWait
	t._completeWait = nil
	t.finishCompleteLocked()
	task := t._completeTask
	if task == nil {
		task = result
		t._completeTask = task
	}
	if wait != nil {
		close(wait)
	}
	t._mu.Unlock()
	return task
}

func (t *DefaultHttpResponse) joinCompleteLocked() threading.Task {
	wait := t._completeWait
	if wait == nil {
		wait = make(chan struct{})
		t._completeWait = wait
	}
	task := threading.NewTaskWithError(func(...any) error {
		<-wait
		t._mu.Lock()
		result := t._completeResult
		t._mu.Unlock()
		return responseTaskError(result)
	})
	t._completeTask = task
	t._mu.Unlock()
	task.Start(nil)
	return task
}

func (t *DefaultHttpResponse) runStart(flush bool, cancellationToken *threading.CancellationToken, callbacks []responseCallback) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("task panic: %v", recovered)
		}
	}()
	if cancellationToken != nil && cancellationToken.IsCancel() {
		return &responseCanceledError{}
	}

	body := t.bodyFeature()
	if err = t.executeResponseCallbacks(callbacks); err != nil {
		if cancellationToken != nil && cancellationToken.IsCancel() {
			return &responseCanceledError{cause: err}
		}
		if !body.HasStarted() {
			t.responseFeature().StatusCode().Set(500)
		}
		return err
	}

	var started threading.Task
	if !flush {
		if deferred, ok := body.(interface {
			StartAsyncDeferred(*threading.CancellationToken) threading.Task
		}); ok {
			started = deferred.StartAsyncDeferred(cancellationToken)
		}
	}
	if started == nil {
		started = body.StartAsync(cancellationToken)
	}
	started.Wait()
	err = responseTaskError(started)
	if err != nil && cancellationToken != nil && cancellationToken.IsCancel() {
		return &responseCanceledError{cause: err}
	}
	return err
}

func (t *DefaultHttpResponse) runComplete(callbacks []responseCallback) (result error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = fmt.Errorf("task panic: %v", recovered)
		}
	}()

	body := t.bodyFeature()
	start := t.start(false, nil)
	start.Wait()
	startErr := responseTaskError(start)
	if isResponseCanceled(startErr) {
		result = startErr
		_ = abortResponseBody(body)
	} else {
		if startErr != nil {
			result = startErr
		}
		completed := body.CompleteAsync()
		completed.Wait()
		if err := responseTaskError(completed); result == nil {
			result = err
		}
	}
	if err := t.executeResponseCallbacks(callbacks); result == nil {
		result = err
	}
	return result
}

func abortResponseBody(body features.IHttpResponseBodyFeature) (result error) {
	if body == nil {
		return nil
	}
	aborter, ok := body.(responseBodyAborter)
	if !ok || aborter == nil {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			result = fmt.Errorf("http response abort panic: %v", recovered)
		}
	}()
	return responseTaskError(aborter.AbortAsync())
}

func (t *DefaultHttpResponse) finishStartLocked(task threading.Task) {
	if t._state != responseStarting {
		return
	}
	if task != nil && task.IsCanceled() {
		t._state = responseFailed
		return
	}
	t._state = responseStarted
}

func (t *DefaultHttpResponse) finishComplete() {
	t._mu.Lock()
	t.finishCompleteLocked()
	t._mu.Unlock()
}

func (t *DefaultHttpResponse) finishCompleteLocked() {
	t._state = responseCompleted
}

func completedResponseTask(err error) threading.Task {
	if err != nil {
		return threading.FromError(err)
	}
	return threading.CompletedTask()
}

func (t *DefaultHttpResponse) OnStarting(callback func(any) threading.Task, state any) {
	if callback == nil {
		panic("http response starting callback cannot be nil")
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._startFired || t._state != responseIdle {
		panic("invalid operate on [IHttpResponse.OnStarting]")
	}
	t._starting = append(t._starting, responseCallback{callback: callback, state: state})
}
func (t *DefaultHttpResponse) OnCompleted(callback func(any) threading.Task, state any) {
	if callback == nil {
		panic("http response completed callback cannot be nil")
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._completedFired {
		panic("invalid operate on [IHttpResponse.OnCompleted]")
	}
	t._completed = append(t._completed, responseCallback{callback: callback, state: state})
}

type responseCallback struct {
	callback func(any) threading.Task
	state    any
}

func (t *DefaultHttpResponse) executeResponseCallbacks(callbacks []responseCallback) (result error) {
	for i := len(callbacks) - 1; i >= 0; i-- {
		func() {
			defer func() {
				if value := recover(); value != nil {
					if result == nil {
						result = fmt.Errorf("http response callback panic: %v", value)
					}
				}
			}()
			if task := callbacks[i].callback(callbacks[i].state); task != nil {
				if t.currentResponseTask(task) {
					// 回调可以重入 StartAsync/CompleteAsync。若它直接返回当前响应
					// 操作的任务，等待该任务会等待正在执行回调的自己。
					return
				}
				task.Wait()
				if err := responseTaskError(task); result == nil {
					result = err
				}
			}
		}()
	}
	return result
}

func (t *DefaultHttpResponse) currentResponseTask(task threading.Task) bool {
	t._mu.Lock()
	defer t._mu.Unlock()
	return task == t._startTask || task == t._completeTask
}

func responseTaskError(task threading.Task) error {
	if task == nil {
		return nil
	}
	task.Wait()
	if failed, ok := task.(threading.TaskWithError); ok {
		if err := failed.Error(); err != nil {
			return err
		}
	}
	if task.IsCanceled() {
		return errors.New("http response task was canceled")
	}
	return nil
}

func buildContentType(contentType, charset string) string {
	contentType = strings.TrimSpace(contentType)
	charset = strings.TrimSpace(charset)
	if contentType == "" {
		return ""
	}
	if charset == "" || strings.Contains(strings.ToLower(contentType), "charset=") {
		return contentType
	}
	return contentType + "; charset=" + charset
}
