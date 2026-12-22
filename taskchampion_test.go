package taskchampion_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zakrywilson/taskchampion-go"
)

func TestVersion(t *testing.T) {
	got, err := taskchampion.Version()
	if err != nil {
		t.Fatalf("Version() error = %v, want nil", err)
	}
	if got.ABIVersion != 1 {
		t.Errorf("Version().ABIVersion = %d, want 1", got.ABIVersion)
	}
	if got.FFIVersion == "" {
		t.Errorf("Version().FFIVersion = %q, want non-empty string", got.FFIVersion)
	}
	if !strings.HasPrefix(got.TaskChampionVersion, "3.") {
		t.Errorf("Version().TaskChampionVersion = %q, want prefix %q", got.TaskChampionVersion, "3.")
	}
	for _, wantFeat := range []string{"bundled", "server-local", "server-sync"} {
		if !slices.Contains(got.Features, wantFeat) {
			t.Errorf("Version().Features = %v, want feature %q", got.Features, wantFeat)
		}
	}
}

func TestValidateUUID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{
			name:  "generated uuid v4",
			input: taskchampion.NewUUID(),
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: taskchampion.ErrInvalidUUID,
		},
		{
			name:    "non uuid text",
			input:   "not-a-uuid",
			wantErr: taskchampion.ErrInvalidUUID,
		},
		{
			name:    "invalid hex character",
			input:   "11111111-1111-4111-8111-11111111111G",
			wantErr: taskchampion.ErrInvalidUUID,
		},
		{
			name:    "uppercase hex character",
			input:   "11111111-1111-4111-8111-11111111111A",
			wantErr: taskchampion.ErrInvalidUUID,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := taskchampion.ValidateUUID(tc.input)
			if !errors.Is(got, tc.wantErr) {
				t.Errorf("ValidateUUID(%q) error = %v, want %v", tc.input, got, tc.wantErr)
			}
		})
	}
}

func TestNewTag(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wantUser      bool
		wantSynthetic bool
		wantErr       error
	}{
		{name: "user/single letter", input: "z", wantUser: true},
		{name: "user/word", input: "work", wantUser: true},
		{name: "user/colon prefix", input: ":prefix", wantUser: true},
		{name: "user/alphanumeric and underscore", input: "a123_456", wantUser: true},
		{name: "user/unicode prefix", input: "\U0001f980testing", wantUser: true},
		{name: "synthetic/waiting", input: "WAITING", wantSynthetic: true},
		{name: "synthetic/active", input: "ACTIVE", wantSynthetic: true},
		{name: "synthetic/pending", input: "PENDING", wantSynthetic: true},
		{name: "synthetic/completed", input: "COMPLETED", wantSynthetic: true},
		{name: "synthetic/deleted", input: "DELETED", wantSynthetic: true},
		{name: "synthetic/blocked", input: "BLOCKED", wantSynthetic: true},
		{name: "synthetic/unblocked", input: "UNBLOCKED", wantSynthetic: true},
		{name: "synthetic/blocking", input: "BLOCKING", wantSynthetic: true},
		{name: "invalid/empty string", input: "", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/colon infix", input: "a:b", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/leading digits", input: "999", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/plus prefix", input: "+plus", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/dash prefix", input: "-dash", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/leading whitespace", input: " lead", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/inner whitespace", input: "a b", wantErr: taskchampion.ErrInvalidTag},
		{name: "invalid/unknown uppercase", input: "NOSUCH", wantErr: taskchampion.ErrInvalidTag},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := taskchampion.NewTag(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewTag(%q) error = %v, want %v", tc.input, err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if got.IsUser() != tc.wantUser || got.IsSynthetic() != tc.wantSynthetic || got.String() != tc.input {
				t.Errorf("NewTag(%q) = {string:%q user:%v synthetic:%v}, want {string:%q user:%v synthetic:%v}",
					tc.input, got.String(), got.IsUser(), got.IsSynthetic(),
					tc.input, tc.wantUser, tc.wantSynthetic)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  taskchampion.Status
	}{
		{name: "pending", input: "pending", want: taskchampion.StatusPending},
		{name: "completed", input: "completed", want: taskchampion.StatusCompleted},
		{name: "deleted", input: "deleted", want: taskchampion.StatusDeleted},
		{name: "recurring", input: "recurring", want: taskchampion.StatusRecurring},
		{name: "unrecognized value", input: "something-new", want: taskchampion.StatusUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := taskchampion.ParseStatus(tc.input)
			if got != tc.want {
				t.Errorf("ParseStatus(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
	if got := taskchampion.StatusPending.String(); got != "pending" {
		t.Errorf("StatusPending.String() = %q, want %q", got, "pending")
	}
}

func TestOpenOnDisk_Lifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	if _, err := taskchampion.OpenOnDisk(ctx, dir, taskchampion.WithCreateIfMissing(false)); err == nil {
		t.Fatalf("OpenOnDisk(%q, createIfMissing=false) error = nil, want non-nil error", dir)
	}

	r, err := taskchampion.OpenOnDisk(ctx, dir)
	if err != nil {
		t.Fatalf("OpenOnDisk(%q) error = %v, want nil", dir, err)
	}

	u := taskchampion.NewUUID()
	err = r.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(u, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Persisted task", ops)
		now := time.Now().UTC().Truncate(time.Second)
		task.SetEntry(&now, ops)
		return nil
	})
	if err != nil {
		t.Fatalf("Replica.Update() error = %v, want nil", err)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("first Replica.Close() error = %v, want nil", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second Replica.Close() error = %v, want nil", err)
	}

	if _, err := r.AllTasks(ctx); !errors.Is(err, taskchampion.ErrClosed) {
		t.Errorf("AllTasks() after Close error = %v, want %v", err, taskchampion.ErrClosed)
	}

	ro, err := taskchampion.OpenOnDisk(ctx, dir, taskchampion.WithAccessMode(taskchampion.AccessModeReadOnly), taskchampion.WithCreateIfMissing(false))
	if err != nil {
		t.Fatalf("OpenOnDisk(%q, ReadOnly) error = %v, want nil", dir, err)
	}
	t.Cleanup(func() { _ = ro.Close() })

	got, err := ro.GetTask(ctx, u)
	if err != nil {
		t.Fatalf("GetTask(%q) error = %v, want nil", u, err)
	}
	if got.Description() != "Persisted task" || got.Status() != taskchampion.StatusPending {
		t.Errorf("GetTask(%q) = {desc:%q status:%q}, want {desc:%q status:%q}",
			u, got.Description(), got.Status(), "Persisted task", taskchampion.StatusPending)
	}

	if _, err := ro.GetTask(ctx, taskchampion.NewUUID()); !errors.Is(err, taskchampion.ErrNotFound) {
		t.Errorf("GetTask(missing) error = %v, want %v", err, taskchampion.ErrNotFound)
	}
	if _, err := ro.GetTaskData(ctx, taskchampion.NewUUID()); !errors.Is(err, taskchampion.ErrNotFound) {
		t.Errorf("GetTaskData(missing) error = %v, want %v", err, taskchampion.ErrNotFound)
	}
	if _, err := ro.GetTask(ctx, "bad"); !errors.Is(err, taskchampion.ErrInvalidUUID) {
		t.Errorf("GetTask(%q) error = %v, want %v", "bad", err, taskchampion.ErrInvalidUUID)
	}
}

func TestReplica_Integration(t *testing.T) {
	ctx := context.Background()
	r, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	u1 := taskchampion.NewUUID()
	u2 := taskchampion.NewUUID()
	entry := time.Unix(1_700_000_000, 0).UTC()
	due := time.Unix(1_700_086_400, 0).UTC()
	wait := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	workTag, _ := taskchampion.NewTag("work")
	waitingSynth, _ := taskchampion.NewTag("WAITING")
	blockedSynth, _ := taskchampion.NewTag("BLOCKED")
	blockingSynth, _ := taskchampion.NewTag("BLOCKING")

	err = r.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(u1, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Parent task", ops)
		task.SetPriority("H", ops)
		task.SetEntry(&entry, ops)
		task.SetDue(&due, ops)
		task.SetWait(&wait, ops)
		if err := task.AddTag(workTag, ops); err != nil {
			return err
		}
		if err := task.AddTag(waitingSynth, ops); !errors.Is(err, taskchampion.ErrInvalidTag) {
			t.Errorf("AddTag(%q) error = %v, want %v", waitingSynth, err, taskchampion.ErrInvalidTag)
		}
		task.AddAnnotation(taskchampion.Annotation{Entry: entry, Description: "First note"}, ops)
		if err := task.SetUDA("proj", "name", "taskchampion-go", ops); err != nil {
			return err
		}
		if err := task.SetLegacyUDA("legacy_key", "legacy_val", ops); err != nil {
			return err
		}
		if err := task.SetLegacyUDA("description", "bad", ops); !errors.Is(err, taskchampion.ErrInvalidArgument) {
			t.Errorf("SetLegacyUDA(%q) error = %v, want %v", "description", err, taskchampion.ErrInvalidArgument)
		}
		task.Start(ops)
		return nil
	})
	if err != nil {
		t.Fatalf("Update(u1) error = %v, want nil", err)
	}

	err = r.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(u2, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Dependent task", ops)
		task.SetEntry(&entry, ops)
		return task.AddDependency(u1, ops)
	})
	if err != nil {
		t.Fatalf("Update(u2) error = %v, want nil", err)
	}

	if err := r.RebuildWorkingSet(ctx, true); err != nil {
		t.Fatalf("RebuildWorkingSet(true) error = %v, want nil", err)
	}

	ws, err := r.WorkingSet(ctx)
	if err != nil {
		t.Fatalf("WorkingSet() error = %v, want nil", err)
	}
	if ws.Len() != 2 || ws.IsEmpty() || ws.LargestIndex() != 2 {
		t.Errorf("WorkingSet() = {len:%d empty:%v largest:%d all:%v}, want {len:2 empty:false largest:2}",
			ws.Len(), ws.IsEmpty(), ws.LargestIndex(), ws.All())
	}
	if gotUUID, ok := ws.ByIndex(1); !ok || gotUUID == "" {
		t.Errorf("WorkingSet.ByIndex(1) = (%q, %v), want non-empty UUID and true", gotUUID, ok)
	}
	if gotIdx, ok := ws.ByUUID(u1); !ok || gotIdx < 1 {
		t.Errorf("WorkingSet.ByUUID(%q) = (%d, %v), want index >= 1 and true", u1, gotIdx, ok)
	}

	allTasks, err := r.AllTasks(ctx)
	if err != nil {
		t.Fatalf("AllTasks() error = %v, want nil", err)
	}
	t1 := allTasks[u1]
	t2 := allTasks[u2]
	if t1 == nil || t2 == nil {
		t.Fatalf("AllTasks() missing expected tasks: t1=%v t2=%v", t1, t2)
	}
	if t1.Priority() != "H" || !t1.IsActive() || !t1.IsWaiting() {
		t.Errorf("t1 state = {prio:%q active:%v waiting:%v}, want {prio:%q active:true waiting:true}",
			t1.Priority(), t1.IsActive(), t1.IsWaiting(), "H")
	}
	if !t1.HasTag(workTag) || !t1.HasTag(waitingSynth) || !t1.HasTag(blockingSynth) || !t1.IsBlocking() {
		t.Errorf("t1 tags/blocking = {tags:%v blocking:%v}, want work, WAITING, BLOCKING", t1.Tags(), t1.IsBlocking())
	}
	if !t2.HasTag(blockedSynth) || !t2.IsBlocked() {
		t.Errorf("t2 tags/blocked = {tags:%v blocked:%v}, want BLOCKED and true", t2.Tags(), t2.IsBlocked())
	}
	if anns := t1.Annotations(); len(anns) != 1 || anns[0].Description != "First note" {
		t.Errorf("t1.Annotations() = %+v, want 1 annotation with description %q", anns, "First note")
	}
	if got, ok := t1.UDA("proj", "name"); !ok || got != "taskchampion-go" {
		t.Errorf("t1.UDA(proj, name) = (%q, %v), want (%q, true)", got, ok, "taskchampion-go")
	}
	if got, ok := t1.LegacyUDA("legacy_key"); !ok || got != "legacy_val" {
		t.Errorf("t1.LegacyUDA(legacy_key) = (%q, %v), want (%q, true)", got, ok, "legacy_val")
	}
	if udas := t1.UDAs(); udas["proj"]["name"] != "taskchampion-go" || udas[""]["legacy_key"] != "legacy_val" {
		t.Errorf("t1.UDAs() = %+v, want proj.name=taskchampion-go and legacy_key=legacy_val", udas)
	}
	if gotDeps := t2.Dependencies(); !slices.Equal(gotDeps, []string{u1}) {
		t.Errorf("t2.Dependencies() = %v, want [%q]", gotDeps, u1)
	}

	dm, err := r.DependencyMap(ctx, true)
	if err != nil {
		t.Fatalf("DependencyMap(true) error = %v, want nil", err)
	}
	if gotDeps := dm.Dependencies(u2); !slices.Equal(gotDeps, []string{u1}) {
		t.Errorf("DependencyMap.Dependencies(%q) = %v, want [%q]", u2, gotDeps, u1)
	}
	if gotDependents := dm.Dependents(u1); !slices.Equal(gotDependents, []string{u2}) {
		t.Errorf("DependencyMap.Dependents(%q) = %v, want [%q]", u1, gotDependents, u2)
	}

	gotUndoPoints, err := r.NumUndoPoints(ctx)
	if err != nil || gotUndoPoints != 2 {
		t.Errorf("NumUndoPoints() = (%d, %v), want (2, nil)", gotUndoPoints, err)
	}
	gotLocalOps, err := r.NumLocalOperations(ctx)
	if err != nil || gotLocalOps == 0 {
		t.Errorf("NumLocalOperations() = (%d, %v), want (>0, nil)", gotLocalOps, err)
	}
	undoOps, err := r.GetUndoOperations(ctx)
	if err != nil || undoOps.IsEmpty() {
		t.Fatalf("GetUndoOperations() = (len=%d, %v), want non-empty and nil error", undoOps.Len(), err)
	}
	committed, err := r.CommitReversedOperations(ctx, undoOps)
	if err != nil || !committed {
		t.Fatalf("CommitReversedOperations() = (%v, %v), want (true, nil)", committed, err)
	}
	if _, err := r.GetTask(ctx, u2); !errors.Is(err, taskchampion.ErrNotFound) {
		t.Errorf("GetTask(u2) after undo error = %v, want %v", err, taskchampion.ErrNotFound)
	}

	err = r.Update(ctx, func(ops *taskchampion.Operations) error {
		t1.Stop(ops)
		if err := t1.RemoveTag(workTag, ops); err != nil {
			return err
		}
		t1.RemoveAnnotation(entry, ops)
		if err := t1.RemoveUDA("proj", "name", ops); err != nil {
			return err
		}
		t1.Done(ops)
		return nil
	})
	if err != nil {
		t.Fatalf("Update(t1 finish) error = %v, want nil", err)
	}

	t1Done, err := r.GetTask(ctx, u1)
	if err != nil {
		t.Fatalf("GetTask(u1) error = %v, want nil", err)
	}
	if t1Done.Status() != taskchampion.StatusCompleted || t1Done.IsActive() || t1Done.HasTag(workTag) || t1Done.End() == nil {
		t.Errorf("t1Done = {status:%q active:%v hasWorkTag:%v end:%v}, want completed, inactive, no work tag, non-nil end",
			t1Done.Status(), t1Done.IsActive(), t1Done.HasTag(workTag), t1Done.End())
	}

	if ops, err := r.GetTaskOperations(ctx, u1); err != nil || ops.IsEmpty() {
		t.Errorf("GetTaskOperations(u1) = (len=%d, %v), want non-empty and nil error", ops.Len(), err)
	}
	if err := r.ExpireTasks(ctx); err != nil {
		t.Errorf("ExpireTasks() error = %v, want nil", err)
	}
	if uuids, err := r.AllTaskUUIDs(ctx); err != nil || !slices.Equal(uuids, []string{u1}) {
		t.Errorf("AllTaskUUIDs() = (%v, %v), want ([%q], nil)", uuids, err, u1)
	}
	if allData, err := r.AllTaskData(ctx); err != nil || len(allData) != 1 {
		t.Errorf("AllTaskData() = (len=%d, %v), want (1, nil)", len(allData), err)
	}
}

func TestReplica_Sync(t *testing.T) {
	ctx := context.Background()
	serverDir := t.TempDir()

	r1, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() r1 error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = r1.Close() })

	r2, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() r2 error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = r2.Close() })

	u := taskchampion.NewUUID()
	err = r1.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(u, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Synced from r1", ops)
		return nil
	})
	if err != nil {
		t.Fatalf("r1.Update() error = %v, want nil", err)
	}

	cfg := taskchampion.LocalServer(serverDir)
	if err := r1.Sync(ctx, cfg, taskchampion.SyncOptions{}); err != nil {
		t.Fatalf("r1.Sync(LocalServer) error = %v, want nil", err)
	}
	if err := r2.Sync(ctx, cfg, taskchampion.SyncOptions{}); err != nil {
		t.Fatalf("r2.Sync(LocalServer) error = %v, want nil", err)
	}

	got, err := r2.GetTask(ctx, u)
	if err != nil {
		t.Fatalf("r2.GetTask(%q) error = %v, want nil", u, err)
	}
	if got.Description() != "Synced from r1" {
		t.Errorf("r2.GetTask(%q).Description() = %q, want %q", u, got.Description(), "Synced from r1")
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := r1.Sync(cancelledCtx, cfg, taskchampion.SyncOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("r1.Sync(cancelledCtx) error = %v, want %v", err, context.Canceled)
	}

	if err := r1.Sync(ctx, taskchampion.AWSServer(taskchampion.AWSConfig{Region: "us-east-1", Bucket: "b"}), taskchampion.SyncOptions{}); !errors.Is(err, taskchampion.ErrUnsupportedBackend) {
		t.Errorf("r1.Sync(AWSServer) error = %v, want %v", err, taskchampion.ErrUnsupportedBackend)
	}
	if err := r1.Sync(ctx, taskchampion.GCPServer(taskchampion.GCPConfig{Bucket: "b"}), taskchampion.SyncOptions{}); !errors.Is(err, taskchampion.ErrUnsupportedBackend) {
		t.Errorf("r1.Sync(GCPServer) error = %v, want %v", err, taskchampion.ErrUnsupportedBackend)
	}
}

func TestReplica_Sync_Cancellation(t *testing.T) {
	newBlockingServer := func(t *testing.T) (*httptest.Server, <-chan struct{}) {
		t.Helper()
		started := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			once.Do(func() { close(started) })
			select {
			case <-release:
			case <-req.Context().Done():
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(func() {
			close(release)
			srv.Close()
		})
		return srv, started
	}

	t.Run("ctx cancelled in flight", func(t *testing.T) {
		srv, started := newBlockingServer(t)
		r, err := taskchampion.OpenInMemory(context.Background())
		if err != nil {
			t.Fatalf("OpenInMemory() error = %v, want nil", err)
		}
		t.Cleanup(func() { _ = r.Close() })

		syncCtx, cancel := context.WithCancel(context.Background())
		defer cancel()

		errCh := make(chan error, 1)
		go func() {
			errCh <- r.Sync(syncCtx, taskchampion.SyncServer(srv.URL, taskchampion.NewUUID(), []byte("secret")), taskchampion.SyncOptions{})
		}()

		select {
		case <-started:
		case err := <-errCh:
			t.Fatalf("Sync() returned early before hitting server: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for Sync HTTP request to start")
		}

		cancel()

		select {
		case err := <-errCh:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Sync() error = %v, want %v", err, context.Canceled)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Sync() did not unblock after ctx cancellation")
		}
	})

	t.Run("ctx timeout in flight", func(t *testing.T) {
		srv, started := newBlockingServer(t)
		r, err := taskchampion.OpenInMemory(context.Background())
		if err != nil {
			t.Fatalf("OpenInMemory() error = %v, want nil", err)
		}
		t.Cleanup(func() { _ = r.Close() })

		// Allow time for debug-build PBKDF2 key derivation so the HTTP request
		// is actively in flight when the deadline expires.
		syncCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()

		errCh := make(chan error, 1)
		go func() {
			errCh <- r.Sync(syncCtx, taskchampion.SyncServer(srv.URL, taskchampion.NewUUID(), []byte("secret")), taskchampion.SyncOptions{})
		}()

		select {
		case <-started:
		case err := <-errCh:
			t.Fatalf("Sync() returned early before hitting server: %v", err)
		case <-time.After(10 * time.Second):
			t.Fatal("timed out waiting for Sync HTTP request to start")
		}

		select {
		case err := <-errCh:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Sync() error = %v, want %v", err, context.DeadlineExceeded)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Sync() did not unblock after ctx timeout")
		}
	})

	t.Run("close during in flight sync", func(t *testing.T) {
		srv, started := newBlockingServer(t)
		r, err := taskchampion.OpenInMemory(context.Background())
		if err != nil {
			t.Fatalf("OpenInMemory() error = %v, want nil", err)
		}

		errCh := make(chan error, 1)
		go func() {
			errCh <- r.Sync(context.Background(), taskchampion.SyncServer(srv.URL, taskchampion.NewUUID(), []byte("secret")), taskchampion.SyncOptions{})
		}()

		select {
		case <-started:
		case err := <-errCh:
			t.Fatalf("Sync() returned early before hitting server: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for Sync HTTP request to start")
		}

		closeDone := make(chan error, 1)
		go func() {
			closeDone <- r.Close()
		}()

		select {
		case err := <-closeDone:
			if err != nil {
				t.Fatalf("Close() error = %v, want nil", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Close() deadlocked while Sync was in flight")
		}

		select {
		case err := <-errCh:
			if err == nil {
				t.Errorf("Sync() error = nil, want non-nil error when interrupted by Close")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Sync() did not return after Close")
		}
	})
}

func TestReplica_Sync_Validation(t *testing.T) {
	ctx := context.Background()
	mem, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = mem.Close() })

	tests := []struct {
		name string
		cfg  taskchampion.ServerConfig
	}{
		{name: "nil config", cfg: nil},
		{name: "empty local dir", cfg: taskchampion.LocalServer("")},
		{name: "empty sync origin", cfg: taskchampion.SyncServer("", taskchampion.NewUUID(), []byte("s"))},
		{name: "invalid sync client id", cfg: taskchampion.SyncServer("https://example.com", "bad-uuid", []byte("s"))},
		{name: "empty aws region", cfg: taskchampion.AWSServer(taskchampion.AWSConfig{Region: "", Bucket: "b"})},
		{name: "empty aws bucket", cfg: taskchampion.AWSServer(taskchampion.AWSConfig{Region: "us-east-1", Bucket: ""})},
		{name: "empty gcp bucket", cfg: taskchampion.GCPServer(taskchampion.GCPConfig{Bucket: ""})},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := mem.Sync(ctx, tc.cfg, taskchampion.SyncOptions{})
			if !errors.Is(err, taskchampion.ErrInvalidArgument) {
				t.Errorf("Sync(%v) error = %v, want %v", tc.cfg, err, taskchampion.ErrInvalidArgument)
			}
		})
	}
}

func TestReplica_Concurrent(t *testing.T) {
	ctx := context.Background()
	serverDir := t.TempDir()
	r, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() error = %v, want nil", err)
	}

	const workers = 32
	var wg sync.WaitGroup
	errs := make(chan error, workers*4)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			u := taskchampion.NewUUID()
			if err := r.Update(ctx, func(ops *taskchampion.Operations) error {
				task, err := taskchampion.CreateTask(u, ops)
				if err != nil {
					return err
				}
				task.SetStatus(taskchampion.StatusPending, ops)
				task.SetDescription("Concurrent task", ops)
				return nil
			}); err != nil {
				errs <- err
				return
			}
			if _, err := r.AllTasks(ctx); err != nil {
				errs <- err
				return
			}
			if id%4 == 0 {
				if err := r.RebuildWorkingSet(ctx, false); err != nil {
					errs <- err
					return
				}
			}
			if id%8 == 0 {
				if err := r.Sync(ctx, taskchampion.LocalServer(serverDir), taskchampion.SyncOptions{}); err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent operation error = %v, want nil", err)
	}

	uuids, err := r.AllTaskUUIDs(ctx)
	if err != nil {
		t.Fatalf("AllTaskUUIDs() error = %v, want nil", err)
	}
	if len(uuids) != workers {
		t.Errorf("len(AllTaskUUIDs()) = %d, want %d", len(uuids), workers)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}
}

func TestReplica_ReadOnlyErrors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	rw, err := taskchampion.OpenOnDisk(ctx, dir)
	if err != nil {
		t.Fatalf("OpenOnDisk(%q) error = %v, want nil", dir, err)
	}
	if err := rw.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	ro, err := taskchampion.OpenOnDisk(ctx, dir, taskchampion.WithAccessMode(taskchampion.AccessModeReadOnly), taskchampion.WithCreateIfMissing(false))
	if err != nil {
		t.Fatalf("OpenOnDisk(%q, ReadOnly) error = %v, want nil", dir, err)
	}
	t.Cleanup(func() { _ = ro.Close() })

	err = ro.Update(ctx, func(ops *taskchampion.Operations) error {
		_, err := taskchampion.CreateTask(taskchampion.NewUUID(), ops)
		return err
	})
	if !errors.Is(err, taskchampion.ErrStorage) {
		t.Errorf("ReadOnly Update() error = %v, want %v", err, taskchampion.ErrStorage)
	}
}

func TestReplica_CommitReversedOperations_NonMatching(t *testing.T) {
	ctx := context.Background()
	mem, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		t.Fatalf("OpenInMemory() error = %v, want nil", err)
	}
	t.Cleanup(func() { _ = mem.Close() })

	bogus := taskchampion.NewOperations()
	bogus.Delete(taskchampion.NewUUID(), map[string]string{})
	got, err := mem.CommitReversedOperations(ctx, bogus)
	if err != nil || got {
		t.Errorf("CommitReversedOperations(non-matching) = (%v, %v), want (false, nil)", got, err)
	}
}

func TestTask_Mutations(t *testing.T) {
	ctx := context.Background()

	t.Run("modified auto updated once", func(t *testing.T) {
		ops := taskchampion.NewOperations()
		u := taskchampion.NewUUID()
		task, err := taskchampion.CreateTask(u, ops)
		if err != nil {
			t.Fatalf("CreateTask(%q) error = %v, want nil", u, err)
		}
		task.SetDescription("First", ops)
		task.SetPriority("M", ops)
		tag, _ := taskchampion.NewTag("alpha")
		if err := task.AddTag(tag, ops); err != nil {
			t.Fatalf("AddTag(%q) error = %v, want nil", tag, err)
		}
		due := time.Unix(1_700_050_000, 0).UTC()
		task.SetDue(&due, ops)

		items := ops.Items()
		// Expected order: Create, Update(modified), Update(description), Update(priority), Update(tag_alpha), Update(due).
		if len(items) != 6 {
			t.Fatalf("len(ops.Items()) = %d, want 6: %+v", len(items), items)
		}
		if items[0].Kind != taskchampion.OpCreate || items[0].UUID != u {
			t.Errorf("items[0] = %+v, want OpCreate for %q", items[0], u)
		}
		if items[1].Kind != taskchampion.OpUpdate || items[1].Property != "modified" || items[1].Value == nil {
			t.Errorf("items[1] = %+v, want auto modified OpUpdate", items[1])
		}
		modCount := 0
		for _, op := range items {
			if op.Kind == taskchampion.OpUpdate && op.Property == "modified" {
				modCount++
			}
		}
		if modCount != 1 {
			t.Errorf("modified op count = %d, want 1", modCount)
		}
		if task.Modified() == nil {
			t.Errorf("task.Modified() = nil, want non-nil")
		}
	})

	t.Run("explicit set modified suppresses auto update", func(t *testing.T) {
		ops := taskchampion.NewOperations()
		u := taskchampion.NewUUID()
		task, err := taskchampion.CreateTask(u, ops)
		if err != nil {
			t.Fatalf("CreateTask(%q) error = %v, want nil", u, err)
		}
		explicitMod := time.Unix(1_700_123_456, 0).UTC()
		task.SetModified(explicitMod, ops)
		task.SetDescription("After explicit modified", ops)

		items := ops.Items()
		if len(items) != 3 {
			t.Fatalf("len(ops.Items()) = %d, want 3: %+v", len(items), items)
		}
		if items[1].Property != "modified" || items[1].Value == nil || *items[1].Value != "1700123456" {
			t.Errorf("items[1] = %+v, want modified=%q", items[1], "1700123456")
		}
		if got := task.Modified(); got == nil || !got.Equal(explicitMod) {
			t.Errorf("task.Modified() = %v, want %v", got, explicitMod)
		}
	})

	t.Run("status end transitions", func(t *testing.T) {
		ops := taskchampion.NewOperations()
		task, err := taskchampion.CreateTask(taskchampion.NewUUID(), ops)
		if err != nil {
			t.Fatalf("CreateTask() error = %v, want nil", err)
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		if got := task.End(); got != nil {
			t.Errorf("task.End() for pending = %v, want nil", got)
		}

		task.SetStatus(taskchampion.StatusCompleted, ops)
		endAfterComplete := task.End()
		if endAfterComplete == nil {
			t.Fatal("task.End() after Completed = nil, want non-nil")
		}

		beforeDeleteOps := ops.Len()
		task.SetStatus(taskchampion.StatusDeleted, ops)
		if got := ops.Len() - beforeDeleteOps; got != 1 {
			t.Errorf("ops emitted for Completed->Deleted = %d, want 1", got)
		}
		if got := task.End(); got == nil || !got.Equal(*endAfterComplete) {
			t.Errorf("task.End() after Deleted = %v, want %v", got, endAfterComplete)
		}

		beforePendingOps := ops.Len()
		task.SetStatus(taskchampion.StatusPending, ops)
		if got := task.End(); got != nil {
			t.Errorf("task.End() after Pending = %v, want nil", got)
		}
		newOps := ops.Items()[beforePendingOps:]
		if len(newOps) != 2 || newOps[0].Property != "end" || newOps[0].OldValue == nil || newOps[0].Value != nil {
			t.Errorf("Pending transition ops = %+v, want end clear op with OldValue and nil Value", newOps)
		}

		task.SetStatus(taskchampion.StatusDeleted, ops)
		if got := task.End(); got == nil {
			t.Errorf("task.End() after Deleted = nil, want non-nil")
		}
		task.SetStatus(taskchampion.StatusRecurring, ops)
		if got := task.End(); got != nil {
			t.Errorf("task.End() after Recurring = %v, want nil", got)
		}
	})

	t.Run("old value and old task undo round trip", func(t *testing.T) {
		r, err := taskchampion.OpenInMemory(ctx)
		if err != nil {
			t.Fatalf("OpenInMemory() error = %v, want nil", err)
		}
		t.Cleanup(func() { _ = r.Close() })

		u := taskchampion.NewUUID()
		err = r.Update(ctx, func(ops *taskchampion.Operations) error {
			td, err := taskchampion.CreateTaskData(u, ops)
			if err != nil {
				return err
			}
			v1 := "v1"
			v2 := "v2"
			td.Update("description", &v1, ops)
			td.Update("description", &v2, ops)
			td.Update("temp", &v1, ops)
			td.Update("temp", nil, ops)

			items := ops.Items()
			if items[1].OldValue != nil || *items[1].Value != "v1" {
				t.Errorf("items[1] = %+v, want OldValue=nil Value=v1", items[1])
			}
			if items[2].OldValue == nil || *items[2].OldValue != "v1" || *items[2].Value != "v2" {
				t.Errorf("items[2] = %+v, want OldValue=v1 Value=v2", items[2])
			}
			if items[4].OldValue == nil || *items[4].OldValue != "v1" || items[4].Value != nil {
				t.Errorf("items[4] = %+v, want OldValue=v1 Value=nil", items[4])
			}
			return nil
		})
		if err != nil {
			t.Fatalf("Update(create) error = %v, want nil", err)
		}

		td, err := r.GetTaskData(ctx, u)
		if err != nil {
			t.Fatalf("GetTaskData(%q) error = %v, want nil", u, err)
		}
		if err := r.Update(ctx, func(ops *taskchampion.Operations) error {
			td.Delete(ops)
			items := ops.Items()
			if len(items) != 1 || items[0].Kind != taskchampion.OpDelete || items[0].OldTask["description"] != "v2" {
				t.Errorf("delete ops = %+v, want OpDelete with OldTask[description]=v2", items)
			}
			return nil
		}); err != nil {
			t.Fatalf("Update(delete) error = %v, want nil", err)
		}

		if _, err := r.GetTaskData(ctx, u); !errors.Is(err, taskchampion.ErrNotFound) {
			t.Errorf("GetTaskData(%q) after delete error = %v, want %v", u, err, taskchampion.ErrNotFound)
		}

		undoOps, err := r.GetUndoOperations(ctx)
		if err != nil {
			t.Fatalf("GetUndoOperations() error = %v, want nil", err)
		}
		committed, err := r.CommitReversedOperations(ctx, undoOps)
		if err != nil || !committed {
			t.Fatalf("CommitReversedOperations() = (%v, %v), want (true, nil)", committed, err)
		}

		restored, err := r.GetTaskData(ctx, u)
		if err != nil {
			t.Fatalf("GetTaskData(%q) after undo error = %v, want nil", u, err)
		}
		if got, ok := restored.Get("description"); !ok || got != "v2" {
			t.Errorf("restored.Get(description) = (%q, %v), want (%q, true)", got, ok, "v2")
		}
	})
}

func TestTask_Methods(t *testing.T) {
	u := taskchampion.NewUUID()
	ops := taskchampion.NewOperations()
	task, err := taskchampion.CreateTask(u, ops)
	if err != nil {
		t.Fatalf("CreateTask(%q) error = %v, want nil", u, err)
	}
	if got := task.StartTime(); got != nil {
		t.Errorf("task.StartTime() before Start = %v, want nil", got)
	}
	task.Start(ops)
	if got := task.StartTime(); got == nil {
		t.Errorf("task.StartTime() after Start = nil, want non-nil")
	}
	task.Stop(ops)
	if got := task.StartTime(); got != nil {
		t.Errorf("task.StartTime() after Stop = %v, want nil", got)
	}
	custom := "custom_val"
	task.SetValue("custom_prop", &custom, ops)
	if got, ok := task.Value("custom_prop"); !ok || got != "custom_val" {
		t.Errorf("task.Value(custom_prop) = (%q, %v), want (%q, true)", got, ok, "custom_val")
	}
	if got := task.RawData().UUID(); got != u {
		t.Errorf("task.RawData().UUID() = %q, want %q", got, u)
	}
	dep := taskchampion.NewUUID()
	if err := task.AddDependency(dep, ops); err != nil {
		t.Fatalf("AddDependency(%q) error = %v, want nil", dep, err)
	}
	if err := task.RemoveDependency(dep, ops); err != nil {
		t.Fatalf("RemoveDependency(%q) error = %v, want nil", dep, err)
	}
	if got := task.Dependencies(); len(got) != 0 {
		t.Errorf("task.Dependencies() = %v, want empty slice", got)
	}
	if err := task.RemoveDependency("bad-uuid", ops); !errors.Is(err, taskchampion.ErrInvalidUUID) {
		t.Errorf("RemoveDependency(bad-uuid) error = %v, want %v", err, taskchampion.ErrInvalidUUID)
	}
	if err := task.SetLegacyUDA("myuda", "123", ops); err != nil {
		t.Fatalf("SetLegacyUDA(myuda) error = %v, want nil", err)
	}
	if err := task.RemoveLegacyUDA("myuda", ops); err != nil {
		t.Fatalf("RemoveLegacyUDA(myuda) error = %v, want nil", err)
	}
	if got, ok := task.LegacyUDA("myuda"); ok {
		t.Errorf("task.LegacyUDA(myuda) = (%q, %v), want (\"\", false)", got, ok)
	}
	if err := task.RemoveLegacyUDA("status", ops); !errors.Is(err, taskchampion.ErrInvalidArgument) {
		t.Errorf("RemoveLegacyUDA(status) error = %v, want %v", err, taskchampion.ErrInvalidArgument)
	}
}

func TestTaskData(t *testing.T) {
	if _, err := taskchampion.CreateTaskData("not-a-uuid", taskchampion.NewOperations()); !errors.Is(err, taskchampion.ErrInvalidUUID) {
		t.Errorf("CreateTaskData(not-a-uuid) error = %v, want %v", err, taskchampion.ErrInvalidUUID)
	}
	u := taskchampion.NewUUID()
	ops := taskchampion.NewOperations()
	td, err := taskchampion.CreateTaskData(u, ops)
	if err != nil {
		t.Fatalf("CreateTaskData(%q) error = %v, want nil", u, err)
	}
	val := "hello"
	td.Update("k", &val, ops)
	props := td.Properties()
	props["k"] = "mutated"
	if got, ok := td.Get("k"); !ok || got != "hello" {
		t.Errorf("td.Get(k) after mutating Properties() copy = (%q, %v), want (%q, true)", got, ok, "hello")
	}
	tdClone := td.Clone()
	tdClone.Update("k", nil, nil)
	if got, ok := td.Get("k"); !ok || got != "hello" {
		t.Errorf("td.Get(k) after mutating Clone() = (%q, %v), want (%q, true)", got, ok, "hello")
	}
}

func TestOperations(t *testing.T) {
	u := taskchampion.NewUUID()
	val := "hello"
	rawOps := taskchampion.NewOperations()
	if !rawOps.IsEmpty() || rawOps.Len() != 0 {
		t.Errorf("NewOperations() = {empty:%v len:%d}, want {empty:true len:0}", rawOps.IsEmpty(), rawOps.Len())
	}
	now := time.Now().UTC().Truncate(time.Second)
	rawOps.Create(u)
	rawOps.Update(u, "p", &val, now)
	rawOps.Delete(u, map[string]string{"p": "hello"})
	rawOps.UndoPoint()
	if rawOps.Len() != 4 || rawOps.IsEmpty() {
		t.Errorf("rawOps = {len:%d empty:%v}, want {len:4 empty:false}", rawOps.Len(), rawOps.IsEmpty())
	}
	clonedOps := rawOps.Clone()
	clonedOps.UndoPoint()
	if rawOps.Len() != 4 || clonedOps.Len() != 5 {
		t.Errorf("Operations.Clone() isolation = {origLen:%d cloneLen:%d}, want {origLen:4 cloneLen:5}", rawOps.Len(), clonedOps.Len())
	}
}
