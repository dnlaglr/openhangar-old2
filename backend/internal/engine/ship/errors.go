package ship

type Reason string

const (
	ReasonBusy              Reason = "busy"
	ReasonNoChanges         Reason = "no_changes"
	ReasonConflict          Reason = "conflict"
	ReasonRemoteRejected    Reason = "remote_rejected"
	ReasonRemoteAuth        Reason = "remote_auth"
	ReasonGHMissing         Reason = "gh_missing"
	ReasonGHUnauthenticated Reason = "gh_unauthenticated"
)

// Error is a failure the user can act on; Reason tells the UI which action to offer.
type Error struct {
	Reason Reason
	Paths  []string
	Err    error
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }
