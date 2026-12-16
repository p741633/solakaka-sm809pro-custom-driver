package app

// Operation state names used by API results. A firmware acknowledgement is
// explicitly distinct from a verified flash persistence or a hardware effect.
const (
	OpIdle            = "idle"
	OpPreparing       = "preparing"
	OpSending         = "sending"
	OpAcknowledged    = "firmware-acknowledged"
	OpSuccess         = "success"
	OpNoChanges       = "no-changes"
	OpPartial         = "partial"
	OpFailed          = "failed"
	OpUnsupported     = "unsupported"
	OpUnverified      = "unverified"
	OpInvalidResponse = "invalid-response"
	OpMock            = "mock"
	OpReadOnly        = "read-only"
)
