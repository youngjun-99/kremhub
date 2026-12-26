package registrymaintenance

import (
	"context"
	"testing"
	"time"
)

func TestPauseWaitsForActiveAndRejectsNewMutations(t *testing.T) {
	if !BeginMutation() {
		t.Fatal("initial mutation rejected")
	}
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		done <- Pause(ctx)
	}()
	time.Sleep(50 * time.Millisecond)
	if BeginMutation() {
		EndMutation()
		t.Fatal("mutation entered while pause pending")
	}
	EndMutation()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if BeginMutation() {
		EndMutation()
		t.Fatal("mutation entered while paused")
	}
	Resume()
	if !BeginMutation() {
		t.Fatal("mutation rejected after resume")
	}
	EndMutation()
}

func TestSecondPauseWaitsForTheFirst(t *testing.T) {
	if err := Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := Pause(ctx); err == nil {
		t.Fatal("two callers hold the pause")
	}
	if BeginMutation() {
		EndMutation()
		t.Fatal("the pause that gave up reopened the registry")
	}
	Resume()
	if err := Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	Resume()
}
