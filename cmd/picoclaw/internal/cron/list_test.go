package cron

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewListSubcommand(t *testing.T) {
	fn := func() string { return "" }
	cmd := newListCommand(fn)

	require.NotNil(t, cmd)

	assert.Equal(t, "List all scheduled jobs", cmd.Short)
}

func TestCronListCmd_HandlesLegacyAndNotificationErrorJobs(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "jobs.json")
	data := `{
  "version": 1,
  "jobs": [
    {
      "id": "legacy-1",
      "name": "Legacy",
      "enabled": true,
      "schedule": {"kind": "every", "everyMs": 60000},
      "payload": {"kind": "agent_turn", "message": "hi"},
      "state": {"lastStatus": "ok"}
    },
    {
      "id": "notify-err-1",
      "name": "NotifyErr",
      "enabled": true,
      "schedule": {"kind": "every", "everyMs": 60000},
      "payload": {"kind": "agent_turn", "message": "hi"},
      "state": {
        "lastStatus": "ok",
        "lastNotificationStatus": "error",
        "lastNotificationError": "message bus closed"
      }
    }
  ]
}`
	require.NoError(t, os.WriteFile(storePath, []byte(data), 0o600))

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	defer func() { os.Stdout = oldStdout }()

	cronListCmd(storePath)
	require.NoError(t, w.Close())

	var buf bytes.Buffer
	_, err = io.Copy(&buf, r)
	require.NoError(t, err)
	out := buf.String()
	assert.True(t, strings.Contains(out, "Legacy (legacy-1)"), "output=%s", out)
	assert.True(t, strings.Contains(out, "NotifyErr (notify-err-1)"), "output=%s", out)
}
