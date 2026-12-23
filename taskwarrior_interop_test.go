package taskchampion_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zakrywilson/taskchampion-go"
)

func requireTaskwarrior3(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("task")
	if err != nil {
		t.Skip("task 3.x CLI not found on PATH")
	}
	out, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil {
		t.Skipf("task --version failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	ver := strings.TrimSpace(string(out))
	if !strings.HasPrefix(ver, "3.") {
		t.Skipf("task version = %q, want 3.x", ver)
	}
	return bin
}

func newTaskwarriorEnv(t *testing.T) (dataDir, taskrc string) {
	t.Helper()
	root := t.TempDir()
	dataDir = filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(%q) error = %v, want nil", dataDir, err)
	}
	taskrc = filepath.Join(root, "taskrc")
	rcContent := "confirmation=no\nhooks=off\nverbose=nothing\ncolor=off\n"
	if err := os.WriteFile(taskrc, []byte(rcContent), 0o644); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v, want nil", taskrc, err)
	}
	// Some self-built Taskwarrior 3 installs include default.theme relative to
	// TASKRC; provide an empty theme file in the isolated temp dir.
	themePath := filepath.Join(root, "default.theme")
	if err := os.WriteFile(themePath, nil, 0o644); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v, want nil", themePath, err)
	}
	return dataDir, taskrc
}

func runTask(t *testing.T, taskBin, dataDir, taskrc string, args ...string) string {
	t.Helper()
	cmd := exec.Command(taskBin, args...)
	cmd.Dir = filepath.Dir(taskrc)
	cmd.Env = append(os.Environ(),
		"TASKDATA="+dataDir,
		"TASKRC="+taskrc,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("task %v failed: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout.String(), stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

func TestTaskwarrior_Interop(t *testing.T) {
	taskBin := requireTaskwarrior3(t)
	ctx := context.Background()

	t.Run("read taskwarrior database", func(t *testing.T) {
		dataDir, taskrc := newTaskwarriorEnv(t)

		runTask(t, taskBin, dataDir, taskrc, "add", "Parent TW3 task", "+work", "priority:H", "project:tcgo", "due:2030-01-15T12:00:00Z")
		u1 := runTask(t, taskBin, dataDir, taskrc, "1", "uuids")
		runTask(t, taskBin, dataDir, taskrc, u1, "annotate", "TW3 annotation")
		runTask(t, taskBin, dataDir, taskrc, u1, "start")

		runTask(t, taskBin, dataDir, taskrc, "add", "Blocked TW3 task", "depends:"+u1)
		u2 := runTask(t, taskBin, dataDir, taskrc, "2", "uuids")

		runTask(t, taskBin, dataDir, taskrc, "add", "Completed TW3 task")
		u3 := runTask(t, taskBin, dataDir, taskrc, "3", "uuids")
		runTask(t, taskBin, dataDir, taskrc, u3, "done")
		// Trigger Taskwarrior's normal working-set garbage collection.
		runTask(t, taskBin, dataDir, taskrc, "next")

		r, err := taskchampion.OpenOnDisk(
			ctx,
			dataDir,
			taskchampion.WithAccessMode(taskchampion.AccessModeReadOnly),
			taskchampion.WithCreateIfMissing(false),
		)
		if err != nil {
			t.Fatalf("OpenOnDisk(%q, ReadOnly) error = %v, want nil", dataDir, err)
		}
		t.Cleanup(func() { _ = r.Close() })

		t1, err := r.GetTask(ctx, u1)
		if err != nil {
			t.Fatalf("GetTask(%q) error = %v, want nil", u1, err)
		}
		workTag, err := taskchampion.NewTag("work")
		if err != nil {
			t.Fatalf("NewTag(work) error = %v, want nil", err)
		}
		if got := t1.Description(); got != "Parent TW3 task" {
			t.Errorf("t1.Description() = %q, want %q", got, "Parent TW3 task")
		}
		if got := t1.Status(); got != taskchampion.StatusPending {
			t.Errorf("t1.Status() = %q, want %q", got, taskchampion.StatusPending)
		}
		if got := t1.Priority(); got != "H" {
			t.Errorf("t1.Priority() = %q, want %q", got, "H")
		}
		if !t1.HasTag(workTag) {
			t.Errorf("t1.HasTag(work) = false, want true (tags=%v)", t1.Tags())
		}
		if !t1.IsActive() {
			t.Errorf("t1.IsActive() = false, want true")
		}
		if !t1.IsBlocking() {
			t.Errorf("t1.IsBlocking() = false, want true")
		}
		if got := t1.Due(); got == nil {
			t.Errorf("t1.Due() = nil, want non-nil")
		}
		if anns := t1.Annotations(); len(anns) != 1 || anns[0].Description != "TW3 annotation" {
			t.Errorf("t1.Annotations() = %+v, want 1 annotation %q", anns, "TW3 annotation")
		}
		if got, ok := t1.LegacyUDA("project"); !ok || got != "tcgo" {
			t.Errorf("t1.LegacyUDA(project) = (%q, %v), want (%q, true)", got, ok, "tcgo")
		}

		t2, err := r.GetTask(ctx, u2)
		if err != nil {
			t.Fatalf("GetTask(%q) error = %v, want nil", u2, err)
		}
		if got := t2.Description(); got != "Blocked TW3 task" {
			t.Errorf("t2.Description() = %q, want %q", got, "Blocked TW3 task")
		}
		if !t2.IsBlocked() {
			t.Errorf("t2.IsBlocked() = false, want true")
		}
		if got := t2.Dependencies(); !slices.Equal(got, []string{u1}) {
			t.Errorf("t2.Dependencies() = %v, want [%q]", got, u1)
		}

		t3, err := r.GetTask(ctx, u3)
		if err != nil {
			t.Fatalf("GetTask(%q) error = %v, want nil", u3, err)
		}
		if got := t3.Status(); got != taskchampion.StatusCompleted {
			t.Errorf("t3.Status() = %q, want %q", got, taskchampion.StatusCompleted)
		}
		if got := t3.End(); got == nil {
			t.Errorf("t3.End() = nil, want non-nil")
		}

		ws, err := r.WorkingSet(ctx)
		if err != nil {
			t.Fatalf("WorkingSet() error = %v, want nil", err)
		}
		if got := ws.Len(); got != 2 {
			t.Errorf("WorkingSet().Len() = %d, want 2 (all=%v)", got, ws.All())
		}
		if _, ok := ws.ByUUID(u1); !ok {
			t.Errorf("WorkingSet().ByUUID(%q) found = false, want true", u1)
		}
		if _, ok := ws.ByUUID(u2); !ok {
			t.Errorf("WorkingSet().ByUUID(%q) found = false, want true", u2)
		}

		dm, err := r.DependencyMap(ctx, true)
		if err != nil {
			t.Fatalf("DependencyMap(true) error = %v, want nil", err)
		}
		if got := dm.Dependencies(u2); !slices.Equal(got, []string{u1}) {
			t.Errorf("DependencyMap.Dependencies(%q) = %v, want [%q]", u2, got, u1)
		}
		if got := dm.Dependents(u1); !slices.Equal(got, []string{u2}) {
			t.Errorf("DependencyMap.Dependents(%q) = %v, want [%q]", u1, got, u2)
		}
	})

	t.Run("write from go read by taskwarrior", func(t *testing.T) {
		dataDir, taskrc := newTaskwarriorEnv(t)

		r, err := taskchampion.OpenOnDisk(ctx, dataDir)
		if err != nil {
			t.Fatalf("OpenOnDisk(%q) error = %v, want nil", dataDir, err)
		}

		u := taskchampion.NewUUID()
		entry := time.Now().UTC().Truncate(time.Second)
		tag, err := taskchampion.NewTag("gointerop")
		if err != nil {
			t.Fatalf("NewTag(gointerop) error = %v, want nil", err)
		}

		err = r.Update(ctx, func(ops *taskchampion.Operations) error {
			task, err := taskchampion.CreateTask(u, ops)
			if err != nil {
				return err
			}
			task.SetStatus(taskchampion.StatusPending, ops)
			task.SetDescription("Created from taskchampion-go", ops)
			task.SetPriority("M", ops)
			task.SetEntry(&entry, ops)
			if err := task.AddTag(tag, ops); err != nil {
				return err
			}
			task.AddAnnotation(taskchampion.Annotation{
				Entry:       entry,
				Description: "Note from Go",
			}, ops)
			return nil
		})
		if err != nil {
			t.Fatalf("Update() error = %v, want nil", err)
		}
		if err := r.RebuildWorkingSet(ctx, true); err != nil {
			t.Fatalf("RebuildWorkingSet(true) error = %v, want nil", err)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("Close() error = %v, want nil", err)
		}

		rawJSON := runTask(t, taskBin, dataDir, taskrc, "export")
		var exported []struct {
			UUID        string   `json:"uuid"`
			Description string   `json:"description"`
			Status      string   `json:"status"`
			Priority    string   `json:"priority"`
			Tags        []string `json:"tags"`
			Annotations []struct {
				Description string `json:"description"`
			} `json:"annotations"`
		}
		if err := json.Unmarshal([]byte(rawJSON), &exported); err != nil {
			t.Fatalf("json.Unmarshal(task export) error = %v\nraw:\n%s", err, rawJSON)
		}
		if len(exported) != 1 {
			t.Fatalf("len(task export) = %d, want 1 (raw=%s)", len(exported), rawJSON)
		}
		got := exported[0]
		if got.UUID != u {
			t.Errorf("exported.UUID = %q, want %q", got.UUID, u)
		}
		if got.Description != "Created from taskchampion-go" {
			t.Errorf("exported.Description = %q, want %q", got.Description, "Created from taskchampion-go")
		}
		if got.Status != "pending" {
			t.Errorf("exported.Status = %q, want %q", got.Status, "pending")
		}
		if got.Priority != "M" {
			t.Errorf("exported.Priority = %q, want %q", got.Priority, "M")
		}
		if !slices.Contains(got.Tags, "gointerop") {
			t.Errorf("exported.Tags = %v, want tag %q", got.Tags, "gointerop")
		}
		if len(got.Annotations) != 1 || got.Annotations[0].Description != "Note from Go" {
			t.Errorf("exported.Annotations = %+v, want 1 annotation %q", got.Annotations, "Note from Go")
		}
	})
}
