package internal_type

import (
	"strings"
	"testing"
)

// Continuation URL paths carry only the CallContext identifier and operation.
func TestCallContextPathsContainNoCredential(t *testing.T) {
	contextID := "00000000-0000-4000-8000-000000000010"
	paths := map[string]string{
		"media":  GetContextMediaPath(contextID),
		"events": GetContextEventPath(contextID),
		"answer": GetContextAnswerPath(contextID),
	}
	for operation, path := range paths {
		t.Run(operation, func(t *testing.T) {
			if !strings.Contains(path, "/calls/"+contextID+"/") {
				t.Fatalf("path = %q", path)
			}
			for _, secretCarrier := range []string{"?", "token", "credential", "jwt"} {
				if strings.Contains(strings.ToLower(path), secretCarrier) {
					t.Errorf("path contains %q: %q", secretCarrier, path)
				}
			}
		})
	}
}
