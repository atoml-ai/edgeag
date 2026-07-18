package codingagent

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestClassifyHTTPError(t *testing.T) {
	cases := []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusUnauthorized, ErrCodeUpstreamAuth, false},
		{http.StatusBadRequest, ErrCodeUpstreamBadRequest, false},
		{http.StatusGatewayTimeout, ErrCodeUpstreamTimeout, true},
		{http.StatusBadGateway, ErrCodeUpstreamUnavailable, true},
	}
	for _, tc := range cases {
		ae := ClassifyHTTPError(tc.status, "boom")
		if ae.Code != tc.code || ae.Retryable != tc.retryable {
			t.Fatalf("status %d: got code=%s retryable=%v", tc.status, ae.Code, ae.Retryable)
		}
	}
}

func TestClassifyTransportError(t *testing.T) {
	ae := ClassifyTransportError(context.DeadlineExceeded)
	if ae.Code != ErrCodeUpstreamTimeout || !ae.Retryable {
		t.Fatalf("deadline: %+v", ae)
	}
	ae = ClassifyTransportError(context.Canceled)
	if ae.Code != ErrCodeAgentCancelled || ae.Retryable {
		t.Fatalf("canceled: %+v", ae)
	}
	ae = ClassifyTransportError(errors.New("connection refused"))
	if ae.Code != ErrCodeUpstreamUnavailable || !IsRetryable(ae) {
		t.Fatalf("refused: %+v", ae)
	}
}
