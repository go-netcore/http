package internal

import (
	"errors"
	"sync"
	"testing"

	"github.com/go-netcore/core"

	"github.com/go-netcore/core/IO"
)

func TestRequestBodyReaderReadsAndReadsToEnd(t *testing.T) {
	reader := &HttpRequestBodyReader{S: newMemoryStream("abcdef")}
	buffer := make([]byte, 3)
	n, err := reader.Read(buffer)
	if err != nil || n != 3 || string(buffer) != "abc" {
		t.Fatalf("Read() = %d, %v, %q", n, err, buffer)
	}
	rest, err := reader.ReadToEnd()
	if err != nil || string(rest) != "def" {
		t.Fatalf("ReadToEnd() = %q, %v", rest, err)
	}
}

func TestRequestBodyReaderReadAsync(t *testing.T) {
	reader := &HttpRequestBodyReader{S: newMemoryStream("abcdef")}
	var result []byte
	reader.ReadAsync(&result, nil).Wait()
	if string(result) != "abcdef" {
		t.Fatalf("ReadAsync result = %q", result)
	}
}

func TestRequestBodyReaderReadAsyncRejectsNilDestination(t *testing.T) {
	reader := &HttpRequestBodyReader{S: newMemoryStream("abcdef")}
	task := reader.ReadAsync(nil, nil)
	task.Wait()
	if err := task.Result(); err == nil {
		t.Fatal("ReadAsync(nil) returned nil error")
	}
}

func TestRequestBodyBufferSupportsSeek(t *testing.T) {
	buffer := core.New[*HttpRequestBodyBuffer](newMemoryStream("abcdef"))
	first, err := buffer.ReadToEnd()
	if err != nil || string(first) != "abcdef" {
		t.Fatalf("first ReadToEnd() = %q, %v", first, err)
	}
	buffer.Seek()
	second, err := buffer.ReadToEnd()
	if err != nil || string(second) != "abcdef" {
		t.Fatalf("second ReadToEnd() = %q, %v", second, err)
	}
}

func TestRequestBodyBufferReadAsync(t *testing.T) {
	buffer := core.New[*HttpRequestBodyBuffer](newMemoryStream("abcdef"))
	var result []byte
	buffer.ReadAsync(&result, nil).Wait()
	if string(result) != "abcdef" {
		t.Fatalf("ReadAsync result = %q", result)
	}
}

func TestRequestBodyBufferConcurrentReadsAreRaceFree(t *testing.T) {
	buffer := core.New[*HttpRequestBodyBuffer](newMemoryStream("0123456789abcdef"))
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value := make([]byte, 1)
			for j := 0; j < 4; j++ {
				_, _ = buffer.Read(value)
			}
		}()
	}
	wg.Wait()
}

func TestRequestBodyBufferReturnsReadErrorWithoutPanic(t *testing.T) {
	expected := errors.New("body read failed")
	buffer := core.New[*HttpRequestBodyBuffer](&failingMemoryStream{err: expected})
	if _, err := buffer.ReadToEnd(); !errors.Is(err, expected) {
		t.Fatalf("ReadToEnd() error = %v, want %v", err, expected)
	}
	var result []byte
	if err := buffer.ReadAsync(&result, nil).Result(); !errors.Is(err, expected) {
		t.Fatalf("ReadAsync() error = %v, want %v", err, expected)
	}
}

type failingMemoryStream struct {
	IO.StreamBase
	err error
}

func (t *failingMemoryStream) Read([]byte) (int, error) { return 0, t.err }
