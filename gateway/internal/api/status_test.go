package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRPCStatusMapping(t *testing.T) {
	for _, tc := range []struct {
		code codes.Code
		want int
	}{
		{codes.InvalidArgument, http.StatusBadRequest},
		{codes.FailedPrecondition, http.StatusConflict},
		{codes.Aborted, http.StatusConflict},
		{codes.DeadlineExceeded, http.StatusGatewayTimeout},
		{codes.Unavailable, http.StatusInternalServerError},
	} {
		rec := httptest.NewRecorder()
		writeServiceError(rec, status.Error(tc.code, "test error"))
		if rec.Code != tc.want {
			t.Errorf("gRPC %s returned HTTP %d, want %d", tc.code, rec.Code, tc.want)
		}
	}
}
