package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
)

func toGRPCError(ctx context.Context, logger *slog.Logger, err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, application.ErrUnauthenticated) {
		return status.Error(codes.Unauthenticated, "missing user identity")
	}

	var verr *application.ValidationError
	if errors.As(err, &verr) {
		violations := make([]*errdetails.BadRequest_FieldViolation, len(verr.Violations))
		for i, v := range verr.Violations {
			violations[i] = &errdetails.BadRequest_FieldViolation{
				Field:       protoFieldForViolation(v.Code, v.Index),
				Description: v.Message,
			}
		}
		st := status.New(codes.InvalidArgument, "Request validation failed.")
		detailed, detErr := st.WithDetails(&errdetails.BadRequest{
			FieldViolations: violations,
		})
		if detErr != nil {
			return st.Err()
		}
		return detailed.Err()
	}

	if errors.Is(err, application.ErrAdNotFound) || errors.Is(err, application.ErrAdVersionNotFound) {
		return status.Error(codes.NotFound, err.Error())
	}

	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "request canceled")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	}

	if status.Code(err) != codes.Unknown {
		return err
	}

	if logger != nil {
		logger.ErrorContext(ctx, "unhandled internal error", slog.Any("error", err))
	}
	return status.Error(codes.Internal, "internal error")
}

func protoFieldForViolation(code application.ViolationCode, index int) string {
	switch code {
	case application.ViolationAdIDRequired:
		return "id"
	case application.ViolationOwnerIDRequired:
		return "owner_id"
	case application.ViolationCityIDRequired:
		return "city_id"
	case application.ViolationCategoryIDRequired, application.ViolationCategoryNotFound:
		return "category_id"
	case application.ViolationNeighbourhoodIDRequired, application.ViolationNeighbourhoodNotFound, application.ViolationNeighbourhoodInactive:
		return "neighbourhood_id"
	case application.ViolationDescriptionTooLong:
		return "description"
	case application.ViolationTooManyPhotos:
		return "photo_urls"
	case application.ViolationPhotoEmpty, application.ViolationPhotoTooLong:
		return indexedField("photo_urls", index)
	case application.ViolationTooManyTargetCategories:
		return "criteria.target_category_ids"
	case application.ViolationTargetCategoryEmpty, application.ViolationTargetCategoryNotFound:
		return indexedField("criteria.target_category_ids", index)
	case application.ViolationTooManyTargetNeighbourhoods:
		return "criteria.target_neighbourhood_ids"
	case application.ViolationTargetNeighbourhoodEmpty,
		application.ViolationTargetNeighbourhoodNotFound,
		application.ViolationTargetNeighbourhoodInactive,
		application.ViolationTargetNeighbourhoodCrossCity:
		return indexedField("criteria.target_neighbourhood_ids", index)
	case application.ViolationInvalidMaxDistance:
		return "criteria.max_distance_km"
	case application.ViolationInvalidAdID:
		return "ad_id"
	case application.ViolationInvalidVersion:
		return "version"
	default:
		return string(code)
	}
}

func indexedField(base string, index int) string {
	if index < 0 {
		return base
	}
	return fmt.Sprintf("%s[%d]", base, index)
}
