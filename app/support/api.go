package support

// APIErrorBody builds the public API error envelope (§4.7):
// {"error": {"message": …, "code": …[, "details": {field: message}]}}.
func APIErrorBody(code, message string, details map[string]string) map[string]any {
	body := map[string]any{"message": message, "code": code}
	if len(details) > 0 {
		body["details"] = details
	}

	return map[string]any{"error": body}
}
