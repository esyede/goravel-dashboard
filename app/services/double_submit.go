package services

import (
	"time"

	"github.com/goravel/framework/support/carbon"
)

// DoubleSubmitWindow: a create repeating one the same actor made this
// recently is a double submit (a retry, or a second click past the
// browser's guard) and gets the first row back instead of a second one.
const DoubleSubmitWindow = 10 * time.Second

func doubleSubmitSince() *carbon.DateTime {
	return carbon.NewDateTime(carbon.Now().SubSeconds(int(DoubleSubmitWindow.Seconds())))
}
