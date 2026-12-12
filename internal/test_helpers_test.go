package internal

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"sync"
	"time"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/IO"
	"github.com/go-netcore/core/threading"
)

type memoryStream struct {
	IO.StreamBase
	mu     sync.Mutex
	reader *bytes.Reader
}

func newMemoryStream(value string) *memoryStream {
	return &memoryStream{reader: bytes.NewReader([]byte(value))}
}

func (t *memoryStream) Read(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reader.Read(p)
}

func (t *memoryStream) Readable() bool { return true }

type fakeRequestFeature struct {
	urlValue      *url.URL
	methodValue   methods.HttpMethod
	schemeValue   string
	hostValue     string
	pathBaseValue string
	pathValue     string
	queryValue    map[string][]string
	queryString   string
	protocol      string
	protoMajor    int
	protoMinor    int
	headers       header.IHeader
	body          IO.Stream
	stream        IO.Stream
	timestamp     time.Time
	chunked       bool
}

func newFakeRequestFeature(path string, body string) *fakeRequestFeature {
	rawURL, _ := url.Parse("http://example.test" + path)
	return &fakeRequestFeature{
		urlValue:    rawURL,
		methodValue: methods.Get(),
		schemeValue: "http",
		hostValue:   "example.test",
		pathValue:   path,
		queryValue:  map[string][]string{},
		queryString: rawURL.RawQuery,
		protocol:    "HTTP/1.1",
		protoMajor:  1,
		protoMinor:  1,
		headers:     header.NewDefaultHeader(),
		body:        newMemoryStream(body),
		stream:      newMemoryStream(body),
		timestamp:   time.Now(),
	}
}

func (t *fakeRequestFeature) Url() core.Property[*url.URL] {
	return core.PropertyFactory(func() *url.URL { return t.urlValue }, func(value *url.URL) { t.urlValue = value })
}
func (t *fakeRequestFeature) Method() core.Property[methods.HttpMethod] {
	return core.PropertyFactory(func() methods.HttpMethod { return t.methodValue }, func(value methods.HttpMethod) { t.methodValue = value })
}
func (t *fakeRequestFeature) Scheme() core.Property[string] {
	return core.PropertyFactory(func() string { return t.schemeValue }, func(value string) { t.schemeValue = value })
}
func (t *fakeRequestFeature) Host() core.Property[string] {
	return core.PropertyFactory(func() string { return t.hostValue }, func(value string) { t.hostValue = value })
}
func (t *fakeRequestFeature) PathBase() core.Property[string] {
	return core.PropertyFactory(func() string { return t.pathBaseValue }, func(value string) { t.pathBaseValue = value })
}
func (t *fakeRequestFeature) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.pathValue }, func(value string) { t.pathValue = value })
}
func (t *fakeRequestFeature) Query() core.Property[map[string][]string] {
	return core.PropertyFactory(func() map[string][]string { return t.queryValue }, func(value map[string][]string) { t.queryValue = value })
}
func (t *fakeRequestFeature) QueryString() string { return t.queryString }
func (t *fakeRequestFeature) Protocol() core.Property[string] {
	return core.PropertyFactory(func() string { return t.protocol }, func(value string) { t.protocol = value })
}
func (t *fakeRequestFeature) ProtoMajor() core.Property[int] {
	return core.PropertyFactory(func() int { return t.protoMajor }, func(value int) { t.protoMajor = value })
}
func (t *fakeRequestFeature) ProtoMinor() core.Property[int] {
	return core.PropertyFactory(func() int { return t.protoMinor }, func(value int) { t.protoMinor = value })
}
func (t *fakeRequestFeature) Headers() core.Property[header.IHeader] {
	return core.PropertyFactory(func() header.IHeader { return t.headers }, func(value header.IHeader) { t.headers = value })
}
func (t *fakeRequestFeature) Stream() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.stream }, func(value IO.Stream) { t.stream = value })
}
func (t *fakeRequestFeature) Body() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.body }, func(value IO.Stream) { t.body = value })
}
func (t *fakeRequestFeature) Timestamp() core.Property[time.Time] {
	return core.PropertyFactory(func() time.Time { return t.timestamp }, func(value time.Time) { t.timestamp = value })
}
func (t *fakeRequestFeature) Chunked() core.Property[bool] {
	return core.PropertyFactory(func() bool { return t.chunked }, func(value bool) { t.chunked = value })
}

var _ features.IHttpRequestFeature = (*fakeRequestFeature)(nil)

type fakeResponseFeature struct {
	status  int
	headers header.IHeader
	request features.IHttpRequestFeature
	body    IO.Stream
}

func newFakeResponseFeature() *fakeResponseFeature {
	return &fakeResponseFeature{status: 200, headers: header.NewDefaultHeader()}
}

func (t *fakeResponseFeature) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *fakeResponseFeature) Headers() header.IHeader { return t.headers }
func (t *fakeResponseFeature) Body() core.Property[IO.Stream] {
	return core.PropertyFactory(func() IO.Stream { return t.body }, func(value IO.Stream) { t.body = value })
}
func (t *fakeResponseFeature) RequestFeature() features.IHttpRequestFeature { return t.request }

var _ features.IHttpResponseFeature = (*fakeResponseFeature)(nil)

type fakeResponseBodyFeature struct {
	mu          sync.Mutex
	started     bool
	completed   bool
	startedN    int
	completeN   int
	abortN      int
	body        bytes.Buffer
	events      []string
	startErr    error
	completeErr error
	writeErr    error
}

func (t *fakeResponseBodyFeature) WriteBody(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.started || t.completed {
		return 0, io.ErrClosedPipe
	}
	t.events = append(t.events, "write")
	if t.writeErr != nil {
		return 0, t.writeErr
	}
	return t.body.Write(p)
}
func (t *fakeResponseBodyFeature) HasStarted() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.started
}
func (t *fakeResponseBodyFeature) StartAsync(cancellationToken *threading.CancellationToken) threading.Task {
	if cancellationToken != nil && cancellationToken.IsCancel() {
		return threading.FromError(errors.New("task was canceled"))
	}
	t.mu.Lock()
	if t.startErr != nil {
		err := t.startErr
		t.mu.Unlock()
		return threading.FromError(err)
	}
	if !t.started {
		t.events = append(t.events, "start")
	}
	t.started = true
	t.startedN++
	t.mu.Unlock()
	return threading.CompletedTask()
}
func (t *fakeResponseBodyFeature) AbortAsync() threading.Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, "abort")
	t.started = true
	t.completed = true
	t.abortN++
	return threading.CompletedTask()
}
func (t *fakeResponseBodyFeature) SendFileAsync(string, int64, int64, *threading.CancellationToken) threading.Task {
	return threading.CompletedTask()
}
func (t *fakeResponseBodyFeature) CompleteAsync() threading.Task {
	t.mu.Lock()
	if t.completeErr != nil {
		err := t.completeErr
		t.mu.Unlock()
		return threading.FromError(err)
	}
	t.events = append(t.events, "complete")
	t.completed = true
	t.completeN++
	t.mu.Unlock()
	return threading.CompletedTask()
}
func (t *fakeResponseBodyFeature) TakeWriter() features.IHttpResponseBodyWriterFeature {
	return nil
}

func (t *fakeResponseBodyFeature) Body() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.body.String()
}

func (t *fakeResponseBodyFeature) Counts() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.startedN, t.completeN
}

func (t *fakeResponseBodyFeature) AbortCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.abortN
}

func (t *fakeResponseBodyFeature) Events() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.events...)
}

var _ features.IHttpResponseBodyFeature = (*fakeResponseBodyFeature)(nil)

type fakeScopeProvider struct {
	id int
}

func (t *fakeScopeProvider) GetService(core.Type) any { return nil }
func (t *fakeScopeProvider) GetRequiredService(core.Type) any {
	panic("not implemented")
}
func (t *fakeScopeProvider) CreateScope() core.IServiceScope { return nil }
func (t *fakeScopeProvider) CreateInstance(core.Type, ...any) any {
	panic("not implemented")
}

type fakeServiceScope struct {
	provider *fakeScopeProvider
	mu       sync.Mutex
	closed   int
}

func (t *fakeServiceScope) ServiceProvider() core.IServiceProvider { return t.provider }
func (t *fakeServiceScope) Close() error {
	t.mu.Lock()
	t.closed++
	t.mu.Unlock()
	return nil
}
func (t *fakeServiceScope) Closed() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.closed
}

type fakeScopeFactory struct {
	mu      sync.Mutex
	created int
	scope   *fakeServiceScope
}

func (t *fakeScopeFactory) CreateScope() core.IServiceScope {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.created++
	if t.scope == nil {
		t.scope = &fakeServiceScope{provider: &fakeScopeProvider{id: t.created}}
	}
	return t.scope
}

func (t *fakeScopeFactory) Created() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.created
}

var _ io.Reader = (*memoryStream)(nil)
