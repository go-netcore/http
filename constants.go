// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package http

import "github.com/go-netcore/abs/http"

const (
	httpScheme               string = "http"
	httpsScheme              string = "https"
	unixPipeHostPrefixScheme string = "unix:/"
	serverFeatures           string = "server.Features"
	applicationServices      string = "application.Services"
)

type IHttpContext = http.IHttpContext
type RequestHandler = http.RequestHandler
