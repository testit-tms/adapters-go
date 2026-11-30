package syncstorage

import "testing"

func TestResolvePortAction(t *testing.T) {
	if got := ResolvePortAction(false, "", "run-b"); got != portStartNew {
		t.Fatalf("free port: got %s", got)
	}
	if got := ResolvePortAction(true, "run-a", "run-a"); got != portAttach {
		t.Fatalf("same id: got %s", got)
	}
	if got := ResolvePortAction(true, "run-a", "run-b"); got != portTryNext {
		t.Fatalf("foreign id: got %s", got)
	}
	if got := ResolvePortAction(true, "", "run-b"); got != portAttach {
		t.Fatalf("legacy health: got %s", got)
	}
}

func TestParsePort(t *testing.T) {
	if ParsePort("", 49152) != 49152 {
		t.Fatal("empty")
	}
	if ParsePort("null", 49152) != 49152 {
		t.Fatal("null")
	}
	if ParsePort("50000", 49152) != 50000 {
		t.Fatal("valid")
	}
}

func TestSyncStorageVersionPinned(t *testing.T) {
	if syncStorageVersion == "" || syncStorageVersion[0] != 'v' {
		t.Fatalf("bad version %q", syncStorageVersion)
	}
	if len(syncStorageVersion) < 6 || syncStorageVersion[:4] != "v0.4" {
		t.Fatalf("expected 0.4.x pin, got %q", syncStorageVersion)
	}
}
