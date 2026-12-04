package support

import "github.com/goravel/framework/contracts/http"

// RequestIDHeader carries the request id in and out.
const RequestIDHeader = "X-Request-Id"

// RequestIDKey is the context key the RequestID middleware stores it under.
const RequestIDKey = "request_id"

// RequestID is the current request's id ("" outside a request).
func RequestID(ctx http.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(RequestIDKey).(string)

	return id
}

// ValidRequestID accepts ids a proxy may send: 8–64 letters, digits, - or _.
func ValidRequestID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}

	return true
}
