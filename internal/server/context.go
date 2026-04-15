package server

import "context"

func withRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, requestID)
}

func requestIDFromContext(ctxProvider interface{ Context() context.Context }) string {
	requestID, ok := ctxProvider.Context().Value(requestIDKey{}).(string)
	if !ok {
		return ""
	}

	return requestID
}
