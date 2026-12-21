package store_test

import (
	"context"
	"strings"
	"testing"

	"url-shortener/internal/store"
)

func TestNewRedisClient_GivesUpAfterRetries(t *testing.T) {
	// Port 1 is closed, so every ping fails.
	_, err := store.NewRedisClient(context.Background(), "redis://127.0.0.1:1")
	if err == nil || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("err = %v, want failure after 3 attempts", err)
	}
}
