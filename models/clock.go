package models

import "time"

// Clock reports the current simulation time.
type Clock interface {
	Now() time.Time
}
