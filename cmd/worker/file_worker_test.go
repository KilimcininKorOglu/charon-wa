package main

import (
	"strings"
	"testing"
)

// otherConfig is a second worker config beside the one of user 7 for the
// application crm that may not send files.
type otherConfig struct {
	userID               int
	application, message string
	enabled, files       bool
}

// runWithoutFiles queues a message with a file and then a text, runs one cycle of
// the worker without files and returns the outcome of the first message and the
// number of sends.
func runWithoutFiles(t *testing.T, other otherConfig) (status int, reason string, sends int) {
	t.Helper()
	client, recorded := recordSends(t)
	useWorkerDatabase(t)
	if _, err := OutboxDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7');
		INSERT INTO outbox (id_outbox, destination, messages, application, client_id, file) VALUES
			(1, '+919000000000', 'with file', 'crm', 7, 'https://example.com/invoice.pdf'), (2, '+919000000000', 'text', 'crm', 7, NULL);
		UPDATE outbox SET insertDateTime = NOW() - INTERVAL '1 minute' WHERE id_outbox = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigDB.Exec(`INSERT INTO outbox_worker_config (user_id, application, message_type, enabled, allow_media) VALUES ($1, $2, $3, $4, $5)`,
		other.userID, other.application, other.message, other.enabled, other.files); err != nil {
		t.Fatal(err)
	}
	worker := NewWorkerInstance(WorkerConfig{UserID: 7, Circle: "sales", Application: "crm", MessageType: "direct"}, client)
	worker.runCycle()
	if err := OutboxDB.QueryRow(`SELECT status, COALESCE(msg_error, '') FROM outbox WHERE id_outbox = 1`).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	return status, reason, len(*recorded)
}

// A user can have two workers for an application, and only one may send files. The
// other must leave a message with a file to it and go on with the next message.
func TestFileIsLeftToTheWorkerThatMaySendIt(t *testing.T) {
	for _, applications := range []string{"*", "shop, crm"} {
		status, reason, sends := runWithoutFiles(t, otherConfig{7, applications, "direct", true, true})
		if status != 0 || sends != 1 {
			t.Errorf("%s: the message with a file has status %d (%s) after %d sends, want it to wait and the text to go", applications, status, reason, sends)
		}
	}
}

// Without a worker that may send the file, the message fails, so that the user
// learns the reason.
func TestFileWithoutAWorkerForItFails(t *testing.T) {
	for name, other := range map[string]otherConfig{
		"another application":    {7, "shop", "direct", true, true},
		"no files either":        {7, "*", "direct", true, false},
		"disabled":               {7, "*", "direct", false, true},
		"for groups":             {7, "*", "group", true, true},
		"config of another user": {8, "*", "direct", true, true},
	} {
		status, reason, sends := runWithoutFiles(t, other)
		if status != 2 || !strings.Contains(reason, "media is not allowed") || sends != 0 {
			t.Errorf("%s: status %d (%s) after %d sends, want a failure with the reason", name, status, reason, sends)
		}
	}
}
