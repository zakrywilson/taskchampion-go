package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/zakrywilson/taskchampion-go"
)

func main() {
	ctx := context.Background()

	ver, err := taskchampion.Version()
	if err != nil {
		log.Fatalf("Version: %v", err)
	}
	fmt.Printf("taskchampion-ffi v%s (ABI v%d, taskchampion v%s, features=%v)\n",
		ver.FFIVersion, ver.ABIVersion, ver.TaskChampionVersion, ver.Features)

	replica, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		log.Fatalf("OpenInMemory: %v", err)
	}
	defer replica.Close()

	workTag, err := taskchampion.NewTag("work")
	if err != nil {
		log.Fatalf("NewTag: %v", err)
	}

	taskUUID := taskchampion.NewUUID()
	if err := replica.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(taskUUID, ops)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Ship taskchampion-go", ops)
		task.SetPriority("H", ops)
		task.SetEntry(&now, ops)
		return task.AddTag(workTag, ops)
	}); err != nil {
		log.Fatalf("Update: %v", err)
	}

	if err := replica.RebuildWorkingSet(ctx, true); err != nil {
		log.Fatalf("RebuildWorkingSet: %v", err)
	}

	task, err := replica.GetTask(ctx, taskUUID)
	if err != nil {
		log.Fatalf("GetTask: %v", err)
	}
	fmt.Printf("Created task %s: %q [%s, prio=%s, tags=%v]\n",
		task.UUID(), task.Description(), task.Status(), task.Priority(), task.Tags())

	// Demonstrate undo: add a second task, then undo the last Update batch.
	tempUUID := taskchampion.NewUUID()
	if err := replica.Update(ctx, func(ops *taskchampion.Operations) error {
		t, err := taskchampion.CreateTask(tempUUID, ops)
		if err != nil {
			return err
		}
		t.SetStatus(taskchampion.StatusPending, ops)
		t.SetDescription("Temporary task (will undo)", ops)
		return nil
	}); err != nil {
		log.Fatalf("Update temp: %v", err)
	}

	undoOps, err := replica.GetUndoOperations(ctx)
	if err != nil {
		log.Fatalf("GetUndoOperations: %v", err)
	}
	committed, err := replica.CommitReversedOperations(ctx, undoOps)
	if err != nil {
		log.Fatalf("CommitReversedOperations: %v", err)
	}
	all, err := replica.AllTaskUUIDs(ctx)
	if err != nil {
		log.Fatalf("AllTaskUUIDs: %v", err)
	}
	fmt.Printf("Undo committed=%v; remaining tasks=%d\n", committed, len(all))
}
