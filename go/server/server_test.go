package server

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPlayerManager_StartMPV(t *testing.T) {
	dir := t.TempDir()
	// Fake mpv: runs until killed, or exits at once for the path "exit"
	script := "#!/bin/sh\nfor last; do :; done\n[ \"$last\" = exit ] && exit 1\nexec sleep 60\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mpv"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := &PlayerManager{ipcSock: filepath.Join(dir, "sock")}
	t.Cleanup(p.StopMPV)

	require.NoError(t, p.StartMPV("movie"))
	first, firstDone := p.cmd, p.done

	require.NoError(t, p.StartMPV("exit"))
	<-firstDone
	assert.NotNil(t, first.ProcessState, "replaced process should be reaped")

	<-p.done
	assert.NotNil(t, p.cmd.ProcessState, "exited process should be reaped")
	assert.Eventually(t, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return !p.playing
	}, time.Second, 10*time.Millisecond)
}
