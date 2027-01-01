package handler

import (
	"net/http"
	"testing"
)

// An admin who gets 404 for a revocation believes that the user has no access. Only a
// missing assignment may answer so.
func TestFailedRevocationIsNotAMissingAssignment(t *testing.T) {
	useAuditData(t)
	revoke := func(instanceID string) int {
		return auditCall{handle: RevokeInstance, params: map[string]string{"id": "2", "instanceId": instanceID}}.send(t, true, "test").Code
	}
	if status := revoke("a"); status != http.StatusNotFound {
		t.Errorf("missing assignment: status = %d, want 404", status)
	}
	if status := revoke("b"); status != http.StatusOK {
		t.Errorf("assignment: status = %d, want 200", status)
	}
	closeDatabases(t)
	if status := revoke("b"); status != http.StatusInternalServerError {
		t.Errorf("without a database: status = %d, want 500", status)
	}
}
