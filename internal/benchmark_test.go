package internal

import (
	"testing"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
)

var (
	benchmarkRequestSink  *DefaultHttpRequest
	benchmarkResponseSink *DefaultHttpResponse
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
