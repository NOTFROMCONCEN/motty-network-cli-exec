package workbench

import (
	"os"
	"testing"
	"time"

	"github.com/vivaui/viva/headless"
	"motty/internal/sftpclient"
	"motty/internal/sshconn"
)

func mustSession(t *testing.T, state *State, id uint32) *Session {
	t.Helper()
	session, ok := state.sessionByIDPointer(id)
	if !ok {
		t.Fatalf("session %d is gone", id)
	}
	return session
}

// secondServer opens another host's terminal and file panel in state, with its
// own in-memory file server, and returns the session and that server.
func secondServer(t *testing.T, state *State, world *world) (*Session, *workbenchSFTPRemote) {
	t.Helper()
	state.activeSection = sectionHosts
	for _, host := range state.hosts {
		if host.ID != state.selectedHostID {
			state.selectedHostID = host.ID
			break
		}
	}
	fake := connect(t, state, world)
	fake.set(func(s *sshconn.Status) {
		s.Phase = sshconn.PhaseConnected
		s.ServerVersion = "SSH-2.0-Test"
		s.Method = "password"
	})
	state.Wake()
	fake.shell(t).say("\x1b[0m")
	state.Wake()
	session, ok := state.sessionByIDPointer(state.activeSessionID)
	if !ok {
		t.Fatal("the second host has no session")
	}
	remote := &workbenchSFTPRemote{
		cwd:     "/home/test",
		entries: map[string][]os.FileInfo{"/home/test": nil},
		files:   map[string][]byte{},
	}
	fake.mu.Lock()
	fake.sftp = remote
	fake.mu.Unlock()
	state.openSFTP(session)
	waitSFTP(t, state, session, func(view *sftpView) bool { return !view.busy })
	return session, remote
}

func TestSFTPRemoteCopyPasteBetweenServers(t *testing.T) {
	state, world, _, _ := liveSession(t)
	// The first server is the terminal's own file panel.
	firstID := state.sessions[0].ID
	firstRemote := &workbenchSFTPRemote{
		cwd: "/home/test",
		entries: map[string][]os.FileInfo{
			"/home/test": {workbenchFileInfo{name: "notes.txt", size: 11, mode: 0o644, when: time.Unix(1_700_000_000, 0)}},
		},
		files: map[string][]byte{"/home/test/notes.txt": []byte("hello world")},
	}
	world.conns[0].mu.Lock()
	world.conns[0].sftp = firstRemote
	world.conns[0].mu.Unlock()
	first := mustSession(t, state, firstID)
	state.openSFTP(first)
	waitSFTP(t, state, first, func(view *sftpView) bool { return !view.busy && len(view.rows) == 1 })
	sourceView := first.files

	second, secondRemote := secondServer(t, state, world)
	destView := second.files
	sourceView.selectRow(sftpRowIndex(t, sourceView, "notes.txt"), 0)
	sourceView.local = false
	if copied, err := state.copySFTPSelection(sourceView); !copied || err != nil {
		t.Fatalf("copy = %t, %v", copied, err)
	}
	destView.local = false
	if !state.pasteSFTPClipboard(destView) {
		t.Fatal("paste did not queue a server-to-server copy")
	}
	waitSFTP(t, state, second, func(view *sftpView) bool {
		return len(view.transfers) == 1 && view.transfers[0].State == sftpclient.TransferCompleted
	})
	secondRemote.mu.Lock()
	body := string(secondRemote.files["/home/test/notes.txt"])
	partial := secondRemote.files["/home/test/.motty.notes.txt.part"]
	secondRemote.mu.Unlock()
	if body != "hello world" || partial != nil {
		t.Fatalf("destination file = %q, partial = %q", body, partial)
	}
	snapshot := destView.transfers[0]
	if snapshot.Operation != sftpclient.OperationRemoteCopy {
		t.Fatalf("transfer operation = %v", snapshot.Operation)
	}
	var described bool
	for index := range state.transfers.entries {
		entry := &state.transfers.entries[index]
		if entry.snapshot.Operation != sftpclient.OperationRemoteCopy {
			continue
		}
		if entry.sourceServer == "" || entry.sourceAddress == "" || entry.server == "" {
			t.Fatalf("transfer center entry misses one end: %+v", entry)
		}
		if entry.title != "notes.txt" {
			t.Fatalf("entry title = %q", entry.title)
		}
		described = true
	}
	if !described {
		t.Fatal("the transfer center has no remote-copy entry")
	}
	if queued, rejected := state.queueRemoteCopies(destView, state.sftpRemoteClipboard().copySource(), "/home/test", "/home/test", []sftpclient.Entry{{Name: "..", Mode: 0o644}}); queued != 0 || rejected != 1 {
		t.Fatalf("unsafe entry name: queued %d, rejected %d", queued, rejected)
	}
	if len(sourceView.outgoingCopies) != 0 {
		t.Fatalf("the source lease outlived the copy: %+v", sourceView.outgoingCopies)
	}
}

func pumpSFTPWindow(t *testing.T, state *State, window *sftpWindow, view *headless.Session, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		state.Wake()
		if err := view.Driver().Pump(); err != nil {
			t.Fatal(err)
		}
		if done() {
			_ = view.Rest()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("window did not settle: busy=%t status=%s error=%s transfers=%+v", window.testRemoteView().busy, window.testRemoteView().status, window.testRemoteView().errorText, window.testRemoteView().transfers)
}
