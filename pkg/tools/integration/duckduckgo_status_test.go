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

func TestDuckDuckGoExtractsCleanUDDGURL(t *testing.T) {
	html := `<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Fsearch%3Fa%3D1%26b%3D2&amp;rut=deadbeef">Example Title</a>`
	provider := &DuckDuckGoSearchProvider{}
	got, err := provider.extractResults(html, 5, "example")
	if err != nil {
		t.Fatalf("extractResults: %v", err)
	}
	want := "https://example.com/search?a=1&b=2"
	if !strings.Contains(got, want) || strings.Contains(got, "rut=") {
		t.Fatalf("got %q, want clean URL %q without tracking params", got, want)
	}
}
