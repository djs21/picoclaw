package integrationtools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebFetchTruncatesAtUTF8Boundary(t *testing.T) {
	withPrivateWebFetchHostsAllowed(t)
	const notice = "\n[Content truncated due to size limit]"
	for _, tc := range []struct {
		name, body, want string
		limit            int
	}{
		{"two bytes", "a\u00e9clair", "a" + notice, 2},
		{"three bytes", "a\u20acb", "a" + notice, 3},
		{"four bytes", "a\U0001f600b", "a" + notice, 4},
		{"exact boundary", "a\u00e9b", "a\u00e9" + notice, 3},
		{"fits", "a\u00e9", "a\u00e9", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			tool, err := NewWebFetchTool(tc.limit, format, testFetchLimit)
			if err != nil {
				t.Fatal(err)
			}
			res := tool.Execute(context.Background(), map[string]any{"url": srv.URL})
			var got struct {
				Text      string
				Truncated bool
			}
			if res.IsError {
				t.Fatal(res.ForLLM)
			}
			if err := json.Unmarshal([]byte(res.ForLLM), &got); err != nil {
				t.Fatal(err)
			}
			if got.Text != tc.want || got.Truncated != (len(tc.body) > tc.limit) {
				t.Fatalf("got %+v, want text %q", got, tc.want)
			}
		})
	}
}
