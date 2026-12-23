package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
)

func TestToGRPCError_BadRequestMapping(t *testing.T) {
	err := toGRPCError(context.Background(), nil, application.NewValidationError(
		application.Violation{Code: application.ViolationCategoryNotFound, Index: -1, Message: "unknown category"},
		application.Violation{Code: application.ViolationTargetNeighbourhoodCrossCity, Index: 1, Message: "cross-city"},
		application.Violation{Code: application.ViolationInvalidMaxDistance, Index: -1, Message: "must be 2, 5, or 10"},
	))

	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %T", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", st.Code())
	}

	details := st.Details()
	if len(details) != 1 {
		t.Fatalf("details len = %d, want 1", len(details))
	}
	br, ok := details[0].(*errdetails.BadRequest)
	if !ok {
		t.Fatalf("detail type = %T, want *errdetails.BadRequest", details[0])
	}
	got := br.GetFieldViolations()
	wantFields := []string{"category_id", "criteria.target_neighbourhood_ids[1]", "criteria.max_distance_km"}
	if len(got) != len(wantFields) {
		t.Fatalf("violations len = %d, want %d", len(got), len(wantFields))
	}
	for i, w := range wantFields {
		if got[i].GetField() != w {
			t.Errorf("violation[%d].Field = %q, want %q", i, got[i].GetField(), w)
		}
	}
}

func TestToGRPCError_SentinelAndContextCodes(t *testing.T) {
	ctx := context.Background()
	if got := status.Code(toGRPCError(ctx, nil, application.ErrUnauthenticated)); got != codes.Unauthenticated {
		t.Errorf("ErrUnauthenticated -> %v, want Unauthenticated", got)
	}
	if got := status.Code(toGRPCError(ctx, nil, application.ErrAdNotFound)); got != codes.NotFound {
		t.Errorf("ErrAdNotFound -> %v, want NotFound", got)
	}
	if got := status.Code(toGRPCError(ctx, nil, application.ErrAdVersionNotFound)); got != codes.NotFound {
		t.Errorf("ErrAdVersionNotFound -> %v, want NotFound", got)
	}
	if got := status.Code(toGRPCError(ctx, nil, fmt.Errorf("wrap: %w", context.Canceled))); got != codes.Canceled {
		t.Errorf("context.Canceled -> %v, want Canceled", got)
	}
	if got := status.Code(toGRPCError(ctx, nil, fmt.Errorf("wrap: %w", context.DeadlineExceeded))); got != codes.DeadlineExceeded {
		t.Errorf("context.DeadlineExceeded -> %v, want DeadlineExceeded", got)
	}
}

func TestToGRPCError_LogsInternalError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	err := toGRPCError(context.Background(), logger, errors.New("pgx connection refused"))
	if got := status.Code(err); got != codes.Internal {
		t.Fatalf("code = %v, want Internal", got)
	}
	if !strings.Contains(buf.String(), "pgx connection refused") {
		t.Errorf("expected internal error to be logged, got %q", buf.String())
	}
}
