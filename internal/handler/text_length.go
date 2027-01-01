package handler

import (
	"fmt"
	"unicode/utf8"
)

// The sizes of columns that several requests write, in characters.
const (
	maxFullName = 100
	maxCircle   = 255
)

// textField is a value of a request and the size of its column in characters.
type textField struct {
	name, value string
	limit       int
}

// optionalField is the textField of a value that the request can omit.
func optionalField(name string, value *string, limit int) textField {
	if value == nil {
		return textField{name: name, limit: limit}
	}
	return textField{name, *value, limit}
}

// tooLong names the first field that its column cannot hold, or returns an empty text.
func tooLong(fields ...textField) string {
	for _, field := range fields {
		if utf8.RuneCountInString(field.value) > field.limit {
			return fmt.Sprintf("Field '%s' has more than %d characters", field.name, field.limit)
		}
	}
	return ""
}
