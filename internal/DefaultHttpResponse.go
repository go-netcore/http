// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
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
	responseCompleting
	responseCompleted
)

type DefaultHttpResponse struct {
	_features       *features.FeatureReferences[responseInterface]
	_r              http.IHttpRequest
	_mu             sync.Mutex
	_starting       []responseCallback
	_completed      []responseCallback
	_startFired     bool
	_completedFired bool
	_startTask      threading.Task
	_completeTask   threading.Task
	_state          responseState
}

func (t *DefaultHttpResponse) Ctor() {
	t._starting = nil
	t._completed = nil
	t._startFired = false
	t._completedFired = false
	t._startTask = nil
	t._completeTask = nil
	t._state = responseIdle
}

func (t *DefaultHttpResponse) Ctor_(feature features.IFeatureCollection, req http.IHttpRequest) {
	t.Ctor()
	t._features = &features.FeatureReferences[responseInterface]{}
	t._features.CtorCollection(feature)
	t._r = req
}

func (t *DefaultHttpResponse) Request() http.IHttpRequest {
	return t._r
}

func (t *DefaultHttpResponse) responseFeature() features.IHttpResponseFeature {
	feature := features.Fetch[responseInterface, features.IHttpResponseFeature, any](t._features, &t._features.Cache.Response, nil, nil)
	if feature == nil {
		panic("http response feature [IHttpResponseFeature] is not available")
	}
	return feature
}

func (t *DefaultHttpResponse) bodyFeature() features.IHttpResponseBodyFeature {
	feature := features.Fetch[responseInterface, features.IHttpResponseBodyFeature, any](t._features, &t._features.Cache.Body, nil, nil)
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
	writer := features.Fetch(t._features, &t._features.Cache.BodyWriter, body, func(state features.IHttpResponseBodyFeature) http.IBodyWriter {
		return state.TakeWriter()
	})
	if writer == nil {
		panic("http response body writer is not available")
	}
	return writer
}
func (t *DefaultHttpResponse) Cookies() cookie.IResponseCookies {
	response := t.responseFeature()
	return features.Fetch(t._features, &t._features.Cache.Cookies, response, func(state features.IHttpResponseFeature) features.IHttpResponseCookiesFeature {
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
	return core.PropertyFactory(func() int64 {
		cl := t.Headers().Get(header.ContentLength)
		if len(cl) > 0 {
			length, _ := strconv.Atoi(cl)
			return int64(length)
		}
		return 0
	}, func(i int64) {
		t.Headers().Set(header.ContentLength, strconv.FormatInt(i, 10))
	})
}
func (t *DefaultHttpResponse) ContentType() core.Property[string] {
	return core.PropertyFactory(func() string {
		return t.Headers().Get(header.ContentType)
	}, func(s string) {
		t.Headers().Set(header.ContentType, s)
	})
}

func (t *DefaultHttpResponse) WriteAsync(content, contentType, charset string, cancellationToken *threading.CancellationToken) threading.Task {
	if value := buildContentType(contentType, charset); value != "" {
		t.Headers().Set(header.ContentType, value)
	}
	return threading.RunTaskWithError(func(states ...any) (err error) {
		defer func() {
			complete := t.CompleteAsync()
			complete.Wait()
			if completeErr := responseTaskError(complete); err == nil {
				err = completeErr
			}
		}()
		start := t.StartAsync(cancellationToken)
		start.Wait()
		if err = responseTaskError(start); err != nil {
			return err
		}
		if _, err = t.WriteBody([]byte(content)); err != nil {
			return fmt.Errorf("http write content error: %w", err)
		}
		return nil
	}, cancellationToken)
}

func (t *DefaultHttpResponse) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	body := t.bodyFeature()
	t._mu.Lock()
	if t._startTask != nil {
		task := t._startTask
		t._mu.Unlock()
		return task
	}
	t._startFired = true
	t._state = responseStarting
	callbacks := append([]responseCallback(nil), t._starting...)
	task := threading.NewTaskWithError(func(states ...any) error {
		if err := executeResponseCallbacks(callbacks); err != nil {
			if !body.HasStarted() {
				t.responseFeature().StatusCode().Set(500)
			}
			return err
		}
		started := body.StartAsync(cancellationToken)
		started.Wait()
		if err := responseTaskError(started); err != nil {
			return err
		}
		t._mu.Lock()
		if t._state == responseStarting {
			t._state = responseStarted
		}
		t._mu.Unlock()
		return nil
	})
	t._startTask = task
	t._mu.Unlock()
	task.Start(cancellationToken)
	return task
}

func (t *DefaultHttpResponse) CompleteAsync() threading.Task {
	body := t.bodyFeature()
	t._mu.Lock()
	if t._completeTask != nil {
		task := t._completeTask
		t._mu.Unlock()
		return task
	}
	t._completedFired = true
	t._state = responseCompleting
	callbacks := append([]responseCallback(nil), t._completed...)
	task := threading.NewTaskWithError(func(states ...any) error {
		var result error
		start := t.StartAsync(nil)
		start.Wait()
		if err := responseTaskError(start); err != nil {
			result = err
		}
		completed := body.CompleteAsync()
		completed.Wait()
		if err := responseTaskError(completed); result == nil {
			result = err
		}
		if err := executeResponseCallbacks(callbacks); result == nil {
			result = err
		}
		t._mu.Lock()
		t._state = responseCompleted
		t._mu.Unlock()
		return result
	})
	t._completeTask = task
	t._mu.Unlock()
	task.Start(nil)
	return task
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

func executeResponseCallbacks(callbacks []responseCallback) (result error) {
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
				task.Wait()
				if err := responseTaskError(task); result == nil {
					result = err
				}
			}
		}()
	}
	return result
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
