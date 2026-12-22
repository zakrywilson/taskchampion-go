package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/zakrywilson/taskchampion-go"
)

func main() {
	ctx := context.Background()

	serverDir, err := os.MkdirTemp("", "taskchampion-go-sync-*")
	if err != nil {
		log.Fatalf("MkdirTemp: %v", err)
	}
	defer os.RemoveAll(serverDir)

	r1, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		log.Fatalf("OpenInMemory r1: %v", err)
	}
	defer r1.Close()

	r2, err := taskchampion.OpenInMemory(ctx)
	if err != nil {
		log.Fatalf("OpenInMemory r2: %v", err)
	}
	defer r2.Close()

	taskUUID := taskchampion.NewUUID()
	if err := r1.Update(ctx, func(ops *taskchampion.Operations) error {
		task, err := taskchampion.CreateTask(taskUUID, ops)
		if err != nil {
			return err
		}
		task.SetStatus(taskchampion.StatusPending, ops)
		task.SetDescription("Sync across replicas", ops)
		return nil
	}); err != nil {
		log.Fatalf("Update r1: %v", err)
	}

	server := taskchampion.LocalServer(serverDir)
	// For a remote taskchampion-sync-server, use:
	//   server := taskchampion.SyncServer("https://sync.example.com", clientUUID, []byte("secret"))
	if err := r1.Sync(ctx, server, taskchampion.SyncOptions{}); err != nil {
		log.Fatalf("Sync r1: %v", err)
	}
	if err := r2.Sync(ctx, server, taskchampion.SyncOptions{}); err != nil {
		log.Fatalf("Sync r2: %v", err)
	}

	synced, err := r2.GetTask(ctx, taskUUID)
	if err != nil {
		log.Fatalf("GetTask r2: %v", err)
	}
	fmt.Printf("Synced task %s to replica 2: %q\n", synced.UUID(), synced.Description())
}
