package internal

import (
	"testing"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

var (
	benchmarkRequestSink  *DefaultHttpRequest
	benchmarkResponseSink *DefaultHttpResponse
	benchmarkPropertySink any
)

func benchmarkRequestCollection() *features.FeatureCollection {
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpRequestFeature](), newFakeRequestFeature("/benchmark", "payload"))
	return collection
}

func BenchmarkDefaultHttpRequestConstruction(b *testing.B) {
	collection := benchmarkRequestCollection()
	b.Run("reflection", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkRequestSink = core.New[*DefaultHttpRequest](collection)
			if benchmarkRequestSink == nil {
				b.Fatal("request constructor returned nil")
			}
		}
	})
	b.Run("direct", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			request := &DefaultHttpRequest{}
			request.Ctor_(collection)
			benchmarkRequestSink = request
			if benchmarkRequestSink == nil {
				b.Fatal("request constructor returned nil")
			}
		}
	})
}

func BenchmarkDefaultHttpResponseConstruction(b *testing.B) {
	collection := benchmarkRequestCollection()
	var request abshttp.IHttpRequest = core.New[*DefaultHttpRequest](collection)
	b.Run("reflection", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkResponseSink = core.New[*DefaultHttpResponse](collection, request)
			if benchmarkResponseSink == nil {
				b.Fatal("response constructor returned nil")
			}
		}
	})
	b.Run("direct", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			response := &DefaultHttpResponse{}
			response.Ctor_(collection, request)
			benchmarkResponseSink = response
			if benchmarkResponseSink == nil {
				b.Fatal("response constructor returned nil")
			}
		}
	})
}

type benchmarkResponseBodyFeature struct {
	started bool
}

func (t *benchmarkResponseBodyFeature) WriteBody(p []byte) (int, error) {
	return len(p), nil
}

func (t *benchmarkResponseBodyFeature) HasStarted() bool {
	return t.started
}

func (t *benchmarkResponseBodyFeature) StartAsync(*threading.CancellationToken) threading.Task {
	t.started = true
	return threading.CompletedTask()
}

func (t *benchmarkResponseBodyFeature) SendFileAsync(string, int64, int64, *threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}

func (t *benchmarkResponseBodyFeature) CompleteAsync() threading.Task {
	return threading.CompletedTask()
}

func (t *benchmarkResponseBodyFeature) TakeWriter() features.IHttpResponseBodyWriterFeature {
	return nil
}

func BenchmarkDefaultHttpResponseStartComplete(b *testing.B) {
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpResponseFeature](), newFakeResponseFeature())
	collection.Set(core.TypeOf[features.IHttpResponseBodyFeature](), &benchmarkResponseBodyFeature{})
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		response.Ctor()
		response.StartAsync(nil).Wait()
		response.CompleteAsync().Wait()
		benchmarkResponseSink = response
	}
}

func BenchmarkDefaultHttpRequestPrebuiltProperties(b *testing.B) {
	collection := benchmarkRequestCollection()
	request := &DefaultHttpRequest{}
	request.Ctor_(collection)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkPropertySink = request.ContentLength()
		benchmarkPropertySink = request.Body()
		benchmarkPropertySink = request.Form()
		benchmarkPropertySink = request.IsHttps()
	}
}

func BenchmarkDefaultHttpResponsePrebuiltProperties(b *testing.B) {
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpResponseFeature](), newFakeResponseFeature())
	response := &DefaultHttpResponse{}
	response.Ctor_(collection, nil)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkPropertySink = response.ContentLength()
		benchmarkPropertySink = response.ContentType()
	}
}
