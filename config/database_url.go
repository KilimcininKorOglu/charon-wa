package config

import (
	"fmt"

	"github.com/lib/pq"
)

// CheckDatabaseURL refuses a URL that the driver cannot read. Call it before the
// connection is opened. The error of the driver quotes the URL with its password, so
// this one names only the variable.
func CheckDatabaseURL(variable, url string) error {
	if _, err := pq.NewConnector(url); err != nil {
		return fmt.Errorf("%s is not a valid PostgreSQL URL. Percent-encode special characters in the user name and the password, for example %%25 for %% and %%2F for /", variable)
	}
	return nil
}
