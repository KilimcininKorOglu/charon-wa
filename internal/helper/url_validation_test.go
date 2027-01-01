package helper

import "testing"

// A webhook or a media URL may use any public address. Addresses of the host,
// of the local network and of the cloud metadata service stay blocked in every
// notation that reaches them. The public addresses are well-known resolvers.
func TestValidateExternalURLSeparatesPublicFromPrivate(t *testing.T) {
	cases := map[string]bool{
		"https://8.8.8.8/hook":                true,
		"https://1.1.1.1/hook":                true,
		"https://[2606:4700:4700::1111]/hook": true,
		"http://127.0.0.1:9/hook":             false,
		"http://10.0.0.5/hook":                false,
		"http://169.254.169.254/latest":       false,
		"http://[::1]/hook":                   false,
		"http://[::ffff:127.0.0.1]/hook":      false,
		"http://[::ffff:10.0.0.5]/hook":       false,
	}
	for url, allowed := range cases {
		if err := ValidateExternalURL(url); (err == nil) != allowed {
			t.Errorf("%s: err = %v, want allowed = %t", url, err, allowed)
		}
	}
}
