package service

import (
	"context"
	"testing"

	"github.com/moh-sso-dashboard/internal/observability"
)

func TestWithRequestClientIDNamesTheCallingClient(t *testing.T) {
	ctx := observability.WithClientID(context.Background(), "ihp-portal")
	original := map[string]interface{}{"method": "GET"}

	got := withRequestClientID(ctx, original)

	if got["client_id"] != "ihp-portal" || got["method"] != "GET" {
		t.Fatalf("metadata = %v, want client_id ihp-portal and method GET", got)
	}
	if _, changed := original["client_id"]; changed {
		t.Fatal("the caller's metadata map was changed")
	}
}

func TestWithRequestClientIDKeepsAnEventsOwnClient(t *testing.T) {
	ctx := observability.WithClientID(context.Background(), "ihp-portal")

	got := withRequestClientID(ctx, map[string]interface{}{"client_id": "clims"})

	if got["client_id"] != "clims" {
		t.Fatalf("client_id = %v, want clims", got["client_id"])
	}
}

func TestWithRequestClientIDWithoutAClientLeavesMetadataAlone(t *testing.T) {
	if got := withRequestClientID(context.Background(), nil); got != nil {
		t.Fatalf("metadata = %v, want nil", got)
	}
	ctx := observability.WithClientID(context.Background(), "ihp-portal")
	if got := withRequestClientID(ctx, nil); got["client_id"] != "ihp-portal" {
		t.Fatalf("metadata = %v, want client_id ihp-portal", got)
	}
}
