package integrationtools

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type duckDuckGoTestTransport struct{ status int }

func (t duckDuckGoTestTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: t.status, Body: io.NopCloser(strings.NewReader("<html>empty fixture</html>"))}, nil
}

func TestDuckDuckGoReportsHTTPFailure(t *testing.T) {
	for _, status := range []int{200, 429, 503} {
		provider := &DuckDuckGoSearchProvider{client: &http.Client{Transport: duckDuckGoTestTransport{status}}}
		result, err := provider.Search(context.Background(), "test", 3, "")
		if status == 200 {
			if err != nil || !strings.Contains(result, "No results") {
				t.Fatalf("successful empty search: %q, %v", result, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), strconv.Itoa(status)) || strings.Contains(err.Error(), "empty fixture") {
			t.Fatalf("HTTP %d: got %q, %v", status, result, err)
		}
	}
}
