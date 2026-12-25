package http

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	std "net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/threading"
)

type stdTestStream struct {
	IO.StreamBase
	mu      sync.Mutex
	reader  *bytes.Reader
	flushes int
}

func newStdTestStream(value string) *stdTestStream {
	return &stdTestStream{reader: bytes.NewReader([]byte(value))}
}

func (t *stdTestStream) Read(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reader.Read(p)
}

func (t *stdTestStream) Close() error { return nil }

func (t *stdTestStream) Flush() error {
	t.mu.Lock()
	t.flushes++
	t.mu.Unlock()
	return nil
}

func (t *stdTestStream) FlushCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.flushes
}

type stdTestRequestFeature struct {
	url         *url.URL
	method      methods.HttpMethod
	scheme      string
	host        string
	pathBase    string
	path        string
	query       map[string][]string
	queryString string
	protocol    string
	protoMajor  int
	protoMinor  int
	headers     header.IHeader
	body        IO.Stream
	stream      IO.Stream
	timestamp   time.Time
	chunked     bool
}

func newStdTestRequestFeature() *stdTestRequestFeature {
	rawURL, _ := url.Parse("https://example.test/path?q=1")
	return &stdTestRequestFeature{
		url:         rawURL,
		method:      methods.Post(),
		scheme:      "https",
		host:        "example.test",
		path:        "/path",
		query:       map[string][]string{"q": {"1"}},
		queryString: "?q=1",
		protocol:    "HTTP/1.1",
		protoMajor:  1,
		protoMinor:  1,
		headers:     header.NewDefaultHeader(),
		body:        newStdTestStream("hello"),
		stream:      newStdTestStream(""),
		timestamp:   time.Now(),
	}
}

func (t *stdTestRequestFeature) Url() core.Property[*url.URL] {
	return core.PropertyFactory(func() *url.URL { return t.url }, func(value *url.URL) { t.url = value })
}
func (t *stdTestRequestFeature) Method() core.Property[methods.HttpMethod] {
	return core.PropertyFactory(func() methods.HttpMethod { return t.method }, func(value methods.HttpMethod) { t.method = value })
}
func (t *stdTestRequestFeature) Scheme() core.Property[string] {
	return core.PropertyFactory(func() string { return t.scheme }, func(value string) { t.scheme = value })
}
func (t *stdTestRequestFeature) Host() core.Property[string] {
	return core.PropertyFactory(func() string { return t.host }, func(value string) { t.host = value })
}
func (t *stdTestRequestFeature) PathBase() core.Property[string] {
	return core.PropertyFactory(func() string { return t.pathBase }, func(value string) { t.pathBase = value })
}
func (t *stdTestRequestFeature) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.path }, func(value string) { t.path = value })
}
func (t *stdTestRequestFeature) Query() core.Property[map[string][]string] {
	return core.PropertyFactory(func() map[string][]string { return t.query }, func(value map[string][]string) { t.query = value })
}
func (t *stdTestRequestFeature) QueryString() string { return t.queryString }
func (t *stdTestRequestFeature) Protocol() core.Property[string] {
	return core.PropertyFactory(func() string { return t.protocol }, func(value string) { t.protocol = value })
}
func (t *stdTestRequestFeature) ProtoMajor() core.Property[int] {
	return core.PropertyFactory(func() int { return t.protoMajor }, func(value int) { t.protoMajor = value })
}
func (t *stdTestRequestFeature) ProtoMinor() core.Property[int] {
	return core.PropertyFactory(func() int { return t.protoMinor }, func(value int) { t.protoMinor = value })
}
func (t *stdTestRequestFeature) Headers() core.Property[header.IHeader] {
	return core.PropertyFactory(func() header.IHeader { return t.headers }, func(value header.IHeader) { t.headers = value })
}
func (t *stdTestRequestFeature) Stream() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.stream }, func(value IO.Stream) { t.stream = value })
}
func (t *stdTestRequestFeature) Body() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.body }, func(value IO.Stream) { t.body = value })
}
func (t *stdTestRequestFeature) Timestamp() core.Property[time.Time] {
	return core.PropertyFactory(func() time.Time { return t.timestamp }, func(value time.Time) { t.timestamp = value })
}
func (t *stdTestRequestFeature) Chunked() core.Property[bool] {
	return core.PropertyFactory(func() bool { return t.chunked }, func(value bool) { t.chunked = value })
}

var _ features.IHttpRequestFeature = (*stdTestRequestFeature)(nil)

type stdTestResponseFeature struct {
	status  int
	headers header.IHeader
	request features.IHttpRequestFeature
	body    IO.Stream
}

func (t *stdTestResponseFeature) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *stdTestResponseFeature) Headers() header.IHeader { return t.headers }
func (t *stdTestResponseFeature) Body() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.body }, func(value IO.Stream) { t.body = value })
}
func (t *stdTestResponseFeature) RequestFeature() features.IHttpRequestFeature { return t.request }

var _ features.IHttpResponseFeature = (*stdTestResponseFeature)(nil)

type stdTestLifetimeFeature struct {
	token *threading.CancellationToken
}

func (t *stdTestLifetimeFeature) RequestAborted() core.Property[*threading.CancellationToken] {
	return core.PropertyFactory(func() *threading.CancellationToken { return t.token }, func(value *threading.CancellationToken) { t.token = value })
}
func (t *stdTestLifetimeFeature) Abort() {}

var _ features.IHttpRequestLifetimeFeature = (*stdTestLifetimeFeature)(nil)

type stdTestConnectionFeature struct {
	stream     IO.Stream
	remoteIP   string
	remotePort int
}

func (t *stdTestConnectionFeature) ConnectionId() core.Property[string] {
	return core.PropertyFactory(func() string { return "connection-1" }, func(string) {})
}
func (t *stdTestConnectionFeature) RemoteAddress() core.Property[string] {
	return core.PropertyFactory(func() string { return t.remoteIP }, func(value string) { t.remoteIP = value })
}
func (t *stdTestConnectionFeature) RemotePort() core.Property[int] {
	return core.PropertyFactory(func() int { return t.remotePort }, func(value int) { t.remotePort = value })
}
func (t *stdTestConnectionFeature) LocalAddress() core.Property[string] {
	return core.PropertyFactory(func() string { return "127.0.0.1" }, func(string) {})
}
func (t *stdTestConnectionFeature) LocalPort() core.Property[int] {
	return core.PropertyFactory(func() int { return 8080 }, func(int) {})
}
func (t *stdTestConnectionFeature) Stream() IO.Stream { return t.stream }

var _ features.IHttpConnectionFeature = (*stdTestConnectionFeature)(nil)

type stdTestTLSFeature struct {
	certificates []tls.Certificate
	state        tls.ConnectionState
}

func (t *stdTestTLSFeature) ClientCertificates() core.Property[[]tls.Certificate] {
	return core.PropertyFactory(func() []tls.Certificate { return t.certificates }, func(value []tls.Certificate) { t.certificates = value })
}

func (t *stdTestTLSFeature) ConnectionState() tls.ConnectionState { return t.state }

var _ features.IHttpsConnectionFeature = (*stdTestTLSFeature)(nil)

func TestToStdMapsRequestResponseTLSContextAndTrailers(t *testing.T) {
	requestFeature := newStdTestRequestFeature()
	requestFeature.headers.Set("x-request-test", "one")
	requestFeature.headers.Set(header.Host, "ignored.example")
	requestFeature.headers.Set(header.ContentLength, "5")
	requestFeature.headers.Set(header.TransferEncoding, "chunked")
	requestFeature.headers.Set(header.Trailer, "X-Trailer-Test")
	requestFeature.chunked = true
	responseBody := newStdTestStream("")
	responseFeature := &stdTestResponseFeature{status: 200, headers: header.NewDefaultHeader(), request: requestFeature, body: responseBody}
	responseFeature.headers.Set("x-response-test", "yes")
	source := threading.NewCancellationTokenSource()
	lifetimeFeature := &stdTestLifetimeFeature{token: source.Token()}
	connectionFeature := &stdTestConnectionFeature{stream: newStdTestStream(""), remoteIP: "127.0.0.1", remotePort: 4321}
	leaf := &x509.Certificate{Subject: pkix.Name{CommonName: "client.example"}, Raw: []byte{0x01, 0x02}}
	tlsFeature := &stdTestTLSFeature{
		certificates: []tls.Certificate{{Leaf: leaf}},
		state: tls.ConnectionState{
			Version:                     tls.VersionTLS13,
			HandshakeComplete:           true,
			DidResume:                   true,
			CipherSuite:                 tls.TLS_AES_128_GCM_SHA256,
			NegotiatedProtocol:          "h2",
			NegotiatedProtocolIsMutual:  true,
			ServerName:                  "example.test",
			PeerCertificates:            []*x509.Certificate{leaf},
			VerifiedChains:              [][]*x509.Certificate{{leaf}},
			SignedCertificateTimestamps: [][]byte{{0x03}},
			OCSPResponse:                []byte{0x04},
			TLSUnique:                   []byte{0x05},
		},
	}

	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpRequestFeature](), requestFeature)
	collection.Set(core.TypeOf[features.IHttpResponseFeature](), responseFeature)
	collection.Set(core.TypeOf[features.IHttpRequestLifetimeFeature](), lifetimeFeature)
	collection.Set(core.TypeOf[features.IHttpConnectionFeature](), connectionFeature)
	collection.Set(core.TypeOf[features.IHttpsConnectionFeature](), tlsFeature)
	ctx := core.New[*DefaultHttpContext](collection)

	request, response := ctx.ToStd()
	if request.Method != string(methods.Post()) {
		t.Fatalf("Method = %q, want POST", request.Method)
	}
	if request.URL.Path != "/path" || request.URL.RawQuery != "q=1" || request.RequestURI != "/path?q=1" {
		t.Fatalf("URL/RequestURI = %s, %q", request.URL, request.RequestURI)
	}
	if request.Proto != "HTTP/1.1" || request.ProtoMajor != 1 || request.ProtoMinor != 1 {
		t.Fatalf("Proto = %s %d.%d", request.Proto, request.ProtoMajor, request.ProtoMinor)
	}
	if request.Host != "example.test" || request.RemoteAddr != "127.0.0.1:4321" {
		t.Fatalf("Host/RemoteAddr = %q/%q", request.Host, request.RemoteAddr)
	}
	if got := request.Header.Get("X-Request-Test"); got != "one" {
		t.Fatalf("request header = %q, want one", got)
	}
	if got := response.Header().Get("X-Response-Test"); got != "yes" {
		t.Fatalf("response header = %q, want yes", got)
	}
	for _, name := range []string{header.Host, header.TransferEncoding, header.ContentLength, header.Trailer} {
		if got := request.Header.Get(name); got != "" {
			t.Fatalf("standard request header %s = %q, want removed", name, got)
		}
	}
	if request.ContentLength != -1 {
		t.Fatalf("ContentLength = %d, want -1 for chunked request", request.ContentLength)
	}
	if got := strings.Join(request.TransferEncoding, ","); got != "chunked" {
		t.Fatalf("TransferEncoding = %q, want chunked", got)
	}
	if request.TLS == nil || !request.TLS.HandshakeComplete {
		t.Fatalf("TLS state = %#v, want completed handshake", request.TLS)
	}
	if request.TLS.Version != tls.VersionTLS13 || request.TLS.CipherSuite != tls.TLS_AES_128_GCM_SHA256 {
		t.Fatalf("TLS version/cipher = %x/%x, want TLS 1.3/AES-128-GCM", request.TLS.Version, request.TLS.CipherSuite)
	}
	if !request.TLS.DidResume || request.TLS.NegotiatedProtocol != "h2" || request.TLS.ServerName != "example.test" {
		t.Fatalf("TLS resume/ALPN/SNI = %v/%q/%q", request.TLS.DidResume, request.TLS.NegotiatedProtocol, request.TLS.ServerName)
	}
	if len(request.TLS.PeerCertificates) != 1 || request.TLS.PeerCertificates[0].Subject.CommonName != "client.example" {
		t.Fatalf("peer certificates = %#v", request.TLS.PeerCertificates)
	}
	if len(request.TLS.VerifiedChains) != 1 || len(request.TLS.VerifiedChains[0]) != 1 {
		t.Fatalf("verified chains = %#v", request.TLS.VerifiedChains)
	}
	if !bytes.Equal(request.TLS.OCSPResponse, []byte{0x04}) || !bytes.Equal(request.TLS.TLSUnique, []byte{0x05}) {
		t.Fatalf("TLS OCSP/unique = %v/%v", request.TLS.OCSPResponse, request.TLS.TLSUnique)
	}
	if values, ok := request.Trailer["X-Trailer-Test"]; !ok || values != nil {
		t.Fatalf("declared trailer = %v, present = %v, want nil value before body read", values, ok)
	}
	if _, ok := response.(std.Flusher); !ok {
		t.Fatal("standard response does not implement http.Flusher")
	}

	request.Header.Set("X-Request-Test", "changed")
	if got := requestFeature.headers.Get("X-Request-Test"); got != "one" {
		t.Fatalf("request header mutation leaked into the framework request: %q", got)
	}

	trailer := header.NewDefaultHeader()
	trailer.Set("x-trailer-test", "done")
	requestFeature.headers.Trailer().Set(trailer)
	if got := requestFeature.headers.Get(header.Trailer); got != "X-Trailer-Test" {
		t.Fatalf("raw Trailer header = %q, want declaration", got)
	}
	data, err := io.ReadAll(request.Body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("body = %q, want hello", data)
	}
	if got := request.Trailer["X-Trailer-Test"]; len(got) != 1 || got[0] != "done" {
		t.Fatalf("trailer = %v, want [done]", got)
	}

	source.Cancel()
	select {
	case <-request.Context().Done():
	case <-time.After(time.Second):
		t.Fatal("standard request context was not canceled with RequestAborted")
	}
	if err := request.Context().Err(); err != context.Canceled {
		t.Fatalf("Context().Err() = %v, want context.Canceled", err)
	}
}

func TestToStdMapsStrictContentLength(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   int64
	}{
		{name: "absent", values: nil, want: 0},
		{name: "valid", values: []string{" 42 "}, want: 42},
		{name: "equivalent repeated", values: []string{"42", "042"}, want: 42},
		{name: "invalid", values: []string{"+42"}, want: -1},
		{name: "conflicting", values: []string{"42", "43"}, want: -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requestFeature := newStdTestRequestFeature()
			if test.values != nil {
				requestFeature.headers.Del(header.ContentLength)
				for _, value := range test.values {
					requestFeature.headers.Add(header.ContentLength, value)
				}
			}
			responseFeature := &stdTestResponseFeature{
				status:  200,
				headers: header.NewDefaultHeader(),
				request: requestFeature,
				body:    newStdTestStream(""),
			}
			collection := core.New[*features.FeatureCollection]()
			collection.Set(core.TypeOf[features.IHttpRequestFeature](), requestFeature)
			collection.Set(core.TypeOf[features.IHttpResponseFeature](), responseFeature)
			collection.Set(core.TypeOf[features.IHttpConnectionFeature](), &stdTestConnectionFeature{stream: newStdTestStream(""), remoteIP: "127.0.0.1", remotePort: 4321})
			ctx := core.New[*DefaultHttpContext](collection)

			request, _ := ctx.ToStd()
			if request.ContentLength != test.want {
				t.Fatalf("ContentLength = %d, want %d", request.ContentLength, test.want)
			}
		})
	}
}

func TestToStdFailsWhenResponseFeatureIsMissing(t *testing.T) {
	ctx := core.New[*DefaultHttpContext](core.New[*features.FeatureCollection]())
	defer func() {
		value := recover()
		if value == nil || !strings.Contains(value.(string), "HTTP response feature") {
			t.Fatalf("panic = %v, want response feature diagnosis", value)
		}
	}()
	ctx.ToStd()
}

func TestToStdFallsBackToClientCertificatesWithoutHTTPSFeature(t *testing.T) {
	requestFeature := newStdTestRequestFeature()
	responseFeature := &stdTestResponseFeature{status: 200, headers: header.NewDefaultHeader(), request: requestFeature, body: newStdTestStream("")}
	connectionFeature := &stdTestConnectionFeature{stream: newStdTestStream(""), remoteIP: "127.0.0.1", remotePort: 4321}
	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[features.IHttpRequestFeature](), requestFeature)
	collection.Set(core.TypeOf[features.IHttpResponseFeature](), responseFeature)
	collection.Set(core.TypeOf[features.IHttpConnectionFeature](), connectionFeature)
	ctx := core.New[*DefaultHttpContext](collection)
	leaf := &x509.Certificate{Subject: pkix.Name{CommonName: "fallback.example"}}
	ctx.Connection().ClientCertificates().Set([]tls.Certificate{{Leaf: leaf}})

	request, _ := ctx.ToStd()
	if request.TLS == nil || !request.TLS.HandshakeComplete {
		t.Fatalf("TLS state = %#v, want fallback handshake state", request.TLS)
	}
	if len(request.TLS.PeerCertificates) != 1 || request.TLS.PeerCertificates[0].Subject.CommonName != "fallback.example" {
		t.Fatalf("fallback peer certificates = %#v", request.TLS.PeerCertificates)
	}
}

func TestDeclareStandardTrailersNormalizesAndFiltersReservedNames(t *testing.T) {
	trailers := declareStandardTrailers(
		map[string][]string{"Existing": {"value"}},
		[]string{"x-one, Content-Length", "Trailer, Transfer-Encoding, x-two"},
	)
	for _, key := range []string{"X-One", "X-Two"} {
		values, ok := trailers[key]
		if !ok || values != nil {
			t.Fatalf("trailer %s = %v, present = %v, want declared with nil value", key, values, ok)
		}
	}
	for _, key := range []string{header.ContentLength, header.Trailer, header.TransferEncoding} {
		if _, ok := trailers[key]; ok {
			t.Fatalf("reserved trailer %s was declared", key)
		}
	}
	if got := trailers["Existing"]; len(got) != 1 || got[0] != "value" {
		t.Fatalf("existing trailer = %v, want [value]", got)
	}
}
