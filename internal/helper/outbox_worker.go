package helper

// OutboxWorkerHeader marks a request of the outbox worker. The API does not count such a
// request toward the limit of an address, if it also has the API key of an admin.
const OutboxWorkerHeader = "X-Charon-Worker"
