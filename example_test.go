package http

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

var app = core.New[*ApplicationBuilder]()

func ExampleApplicationBuilder_Use() {
	app.Use(func(next http.RequestHandler) http.RequestHandler {
		return func(ctx http.IHttpContext) threading.Task {
			// do something...
			return next(ctx)
		}
	})
}
func ExampleApplicationBuilder_UseAsync() {
	app.UseAsync(func(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
		// do something...
		return next(ctx)
	})
}
