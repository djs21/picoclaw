package redact

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSetSecretsAndText_ExactAndJSONEscaped(t *testing.T) {
	t.Cleanup(func() { SetSecrets(nil) })

	SetSecrets([]string{
		"sk-exact-secret-123456",
		"tok&with<special>\"chars\\here",
		"short",
		"",
		"   ",
	})

	// Exact plain value
	assert.Equal(t, "key="+Marker, Text("key=sk-exact-secret-123456"))

	// JSON-escaped value
	escaped := `{"token":"tok\u0026with\u003cspecial\u003e\"chars\\here"}`
	assert.Equal(t, `{"token":"`+Marker+`"}`, Text(escaped))

	// Short/empty secrets are ignored so ordinary text stays untouched
	assert.Equal(t, "a short sentence", Text("a short sentence"))
}

func TestSetSecretsAndText_LongestFirstOverlap(t *testing.T) {
	t.Cleanup(func() { SetSecrets(nil) })

	SetSecrets([]string{
		"my-secret-key",
		"my-secret-key-extended",
	})

	assert.Equal(t, "val="+Marker, Text("val=my-secret-key-extended"))
}

func TestText_HeuristicPatterns(t *testing.T) {
	t.Cleanup(func() { SetSecrets(nil) })

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "openai style key",
			in:   "Authorization: Bearer sk-proj-1234567890abcdefghijklmnop",
			want: "Authorization: Bearer " + Marker,
		},
		{
			name: "telegram bot token",
			in:   "https://api.telegram.org/bot123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw/getMe",
			want: "https://api.telegram.org/bot" + Marker + "/getMe",
		},
		{
			name: "github token",
			in:   "token is ghp_1234567890abcdefghijklmnopqrstuvwxyz",
			want: "token is " + Marker,
		},
		{
			name: "url credential",
			in:   "postgres://admin:supersecretpw@db.internal:5432/app",
			want: "postgres://admin:" + Marker + "@db.internal:5432/app",
		},
		{
			name: "env assignment",
			in:   `api_key="my_very_secret_value_123"`,
			want: `api_key="` + Marker + `"`,
		},
		{
			name: "ordinary text unchanged",
			in:   "server started on port 8080",
			want: "server started on port 8080",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Text(tc.in))
		})
	}
}

func TestSetSecrets_ConcurrentSafety(t *testing.T) {
	t.Cleanup(func() { SetSecrets(nil) })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				SetSecrets([]string{"concurrent-secret-abcdef", "another-secret-012345"})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = Text("leak concurrent-secret-abcdef here")
			}
		}()
	}
	wg.Wait()
}
