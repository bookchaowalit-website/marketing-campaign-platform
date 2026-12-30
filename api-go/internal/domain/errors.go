package domain

import "errors"

// ErrNotFound means the row does not exist in the caller's organization. A row
// that belongs to another organization gives the same error on purpose, so an
// ID cannot be probed for existence.
var ErrNotFound = errors.New("not found")

// ErrNoOrganization means the user has no active membership, so no
// organization can be resolved for the request.
var ErrNoOrganization = errors.New("user does not belong to an active organization")
