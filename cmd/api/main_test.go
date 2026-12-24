package main

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestRunStopsOnlyWhenCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		stopped := false
		go func() {
			run(ctx)
			stopped = true
		}()

		synctest.Wait()
		if stopped {
			t.Fatal("run returned before the context was cancelled")
		}

		cancel()
		synctest.Wait()
		if !stopped {
			t.Fatal("run did not return after the context was cancelled")
		}
	})
}
