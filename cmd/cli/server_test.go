package cli

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mihaiflorentin88/ffxiv-census/port/contract"
)

// stubDriver stands in for a live database driver; waitForDatabase only
// checks that one was returned.
type stubDriver struct{ contract.DatabaseDriver }

func TestWaitForDatabase(t *testing.T) {
	live := &stubDriver{}

	tests := []struct {
		name      string
		nilCalls  int // calls that return no driver before one succeeds; -1 = never succeeds
		timeout   time.Duration
		wantErr   bool
		wantCalls int
	}{
		{name: "available on first try", nilCalls: 0, timeout: time.Second, wantCalls: 1},
		{name: "available after retries", nilCalls: 3, timeout: time.Second, wantCalls: 4},
		{name: "never available", nilCalls: -1, timeout: 50 * time.Millisecond, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			get := func() contract.DatabaseDriver {
				calls++
				if tt.nilCalls < 0 || calls <= tt.nilCalls {
					return nil
				}
				return live
			}

			driver, err := waitForDatabase(context.Background(), get, tt.timeout, time.Millisecond)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got driver %v", driver)
				}
				if driver != nil {
					t.Fatalf("want nil driver on error, got %v", driver)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if driver != live {
				t.Fatalf("want the live driver, got %v", driver)
			}
			if calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func TestWaitForDatabase_StopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	get := func() contract.DatabaseDriver { return nil }

	_, err := waitForDatabase(ctx, get, time.Hour, time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
