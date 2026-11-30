package core

import "testing"

func TestStartupProjectIDUsesRegisteredName(t *testing.T) {
	storeTestHome(t)
	target := ProjectProfile{ID: "proj-selected", Name: "Workspace", Path: t.TempDir()}
	saved := ProjectProfile{ID: "proj-saved", Name: target.Name, Path: t.TempDir(), IsActive: true}
	SaveProjectsIndex(map[string]ProjectProfile{target.ID: target, saved.ID: saved})

	e := NewEngine(Config{RepoName: target.ID})
	t.Cleanup(e.Close)
	if selected := e.GetActiveProject(); selected == nil || selected.ID != target.ID {
		t.Fatalf("control selected %+v; expected explicit project %s", selected, target.ID)
	}
	t.Log("CONTROL OK: explicit ID selects the intended project even with a duplicate name")
	if got := e.Repo(); got != target.Name {
		t.Fatalf("EXPECTED: project name %q; ACTUAL: %q; PROBLEM CONFIRMED", target.Name, got)
	}
	if got := e.repoName(); got != target.Name {
		t.Fatalf("configured repo label = %q; want %q", got, target.Name)
	}

	unregistered := NewEngine(Config{RepoName: "CustomLabel"})
	t.Cleanup(unregistered.Close)
	if got := unregistered.Repo(); got != "CustomLabel" {
		t.Fatalf("unregistered repo label = %q; want CustomLabel", got)
	}
}
