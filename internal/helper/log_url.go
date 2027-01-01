package helper

import (
	"errors"
	"net/url"
)

// LogURL returns the scheme and the host of a user's URL for the log. The rest can
// hold a password or a token.
func LogURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "an invalid URL"
	}
	return SanitizeLogValue(parsed.Scheme + "://" + parsed.Host)
}

var errUnreadableURL = errors.New("the URL cannot be parsed")

// HideURL shortens the URL in an error of net/http or net/url with LogURL.
func HideURL(err error) error {
	failed, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}
	if failed.Op == "parse" {
		return errUnreadableURL // the reason can quote a part of the password
	}
	return &url.Error{Op: failed.Op, URL: LogURL(failed.URL), Err: failed.Err}
}
