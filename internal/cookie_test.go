package internal

import (
	"strings"
	"testing"

	"github.com/go-netcore/core"

	"github.com/go-netcore/abs/http/cookie"
	"github.com/go-netcore/abs/http/header"
)

func TestRequestCookieParsesOnceAndFindsValues(t *testing.T) {
	cookies := &DefaultRequestCookie{R: []string{"a=1; b=2"}}
	if ok, value := cookies.TryGetValue("a"); !ok || value != "1" {
		t.Fatalf("a = %q, %v", value, ok)
	}
	if !cookies.L {
		t.Fatal("cookie source was not marked as loaded")
	}
	if cookies.Count() != 2 || !cookies.ContainsKey("b") {
		t.Fatalf("unexpected cookie set: %#v", cookies.Store())
	}
}

func TestRequestCookieReturnsSnapshots(t *testing.T) {
	cookies := &DefaultRequestCookie{R: []string{"a=1; b=2"}}
	store := cookies.Store()
	store["a"] = "mutated"
	delete(store, "b")
	if ok, value := cookies.TryGetValue("a"); !ok || value != "1" {
		t.Fatalf("a = %q, %v, want original value", value, ok)
	}
	if !cookies.ContainsKey("b") {
		t.Fatal("Store mutation removed an internal cookie")
	}

	builders := cookies.Cookies()
	if len(builders) == 0 {
		t.Fatal("Cookies() returned no builders")
	}
	builders[0].Name().Set("mutated")
	if ok, _ := cookies.TryGetValue("a"); !ok {
		t.Fatal("Cookies mutation changed the internal builder slice")
	}
}

func TestResponseCookieAppendDelete(t *testing.T) {
	headers := header.NewDefaultHeader()
	headers.Set("X-Other", "keep")
	cookies := core.New[*DefaultResponseCookie](headers)
	cookies.Append("a", "1", false)
	cookies.AppendWithOptions("b", "2", cookie.Options{}, false)
	cookies.Append("c", "3", false)
	cookies.Delete("b", false)

	if got := headers.Get("X-Other"); got != "keep" {
		t.Fatalf("unrelated header = %q", got)
	}
	if headers.ContainsKey("b") {
		t.Fatal("Delete removed a header with the cookie name instead of Set-Cookie")
	}
	values := headers.Values(header.SetCookie)
	joined := strings.Join(values, "\n")
	if strings.Contains(joined, "b=2") {
		t.Fatalf("deleted cookie remains in Set-Cookie: %q", joined)
	}
	if !strings.Contains(joined, "a=1") || !strings.Contains(joined, "c=3") {
		t.Fatalf("unexpected Set-Cookie values: %q", joined)
	}
	if !strings.Contains(joined, "b=;") || !strings.Contains(joined, "Max-Age=0") {
		t.Fatalf("expired deletion cookie missing: %q", joined)
	}
	if strings.Contains(joined, "SameSite=None") {
		t.Fatalf("delete cookie unexpectedly contains SameSite=None: %q", joined)
	}
}

func TestResponseCookieDeleteWithoutExistingCookie(t *testing.T) {
	headers := header.NewDefaultHeader()
	cookies := core.New[*DefaultResponseCookie](headers)
	cookies.Delete("session", false)
	values := headers.Values(header.SetCookie)
	if len(values) != 1 || !strings.Contains(values[0], "session=") {
		t.Fatalf("Set-Cookie = %v", values)
	}
}

func TestResponseCookieAppendWithOptionsUsesSecurePolicy(t *testing.T) {
	builder := core.New[*cookie.Builder]()
	builder.Name().Set("session")
	builder.Value().Set("value")
	builder.SameSiteMode().Set(cookie.None)
	builder.SecurePolicy().Set(cookie.NonePolicy)
	options := builder.Build()

	headers := header.NewDefaultHeader()
	cookies := core.New[*DefaultResponseCookie](headers)
	cookies.AppendWithOptions("session", "value", options, false)

	values := headers.Values(header.SetCookie)
	if len(values) != 1 {
		t.Fatalf("Set-Cookie count = %d, want 1", len(values))
	}
	if !strings.Contains(values[0], "; Secure") || !strings.Contains(values[0], "; SameSite=None") {
		t.Fatalf("Set-Cookie = %q, want Secure and SameSite=None", values[0])
	}
}

func TestResponseCookieAppendWithOptionsFollowsRequestTLS(t *testing.T) {
	builder := core.New[*cookie.Builder]()
	builder.Name().Set("session")
	builder.Value().Set("value")
	builder.SecurePolicy().Set(cookie.SameAsRequest)
	options := builder.Build()

	httpHeaders := header.NewDefaultHeader()
	httpCookies := core.New[*DefaultResponseCookie](httpHeaders)
	httpCookies.AppendWithOptions("session", "value", options, false)
	if got := httpHeaders.Get(header.SetCookie); strings.Contains(got, "; Secure") {
		t.Fatalf("HTTP Set-Cookie = %q, want no Secure", got)
	}

	httpsHeaders := header.NewDefaultHeader()
	httpsCookies := core.New[*DefaultResponseCookie](httpsHeaders)
	httpsCookies.AppendWithOptions("session", "value", options, true)
	if got := httpsHeaders.Get(header.SetCookie); !strings.Contains(got, "; Secure") {
		t.Fatalf("HTTPS Set-Cookie = %q, want Secure", got)
	}
}
