package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/labstack/echo/v4"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// effect tells a client how careful it must be with a tool.
type effect int

const (
	reads    effect = iota // changes nothing
	adds                   // creates or changes something
	sends                  // reaches other people on WhatsApp
	destroys               // deletes something or ends an access
)

// tool describes one API route. Its fields go into the placeholders of the path, then into
// the query of a GET or DELETE, else into the body.
type tool struct {
	name, title, description string
	effect                   effect
	method, path             string // the path can hold default query values
	form                     bool   // the route reads a form instead of JSON
	fields                   []field
}

// field is one argument, with the name that the API uses.
type field struct {
	name     string
	required bool
	schema   *jsonschema.Schema
}

// must marks the argument as required.
func (f field) must() field {
	f.required = true
	return f
}

func typed(kind, name, description string) field {
	return field{name: name, schema: &jsonschema.Schema{Type: kind, Description: description}}
}

func text(name, description string) field    { return typed("string", name, description) }
func integer(name, description string) field { return typed("integer", name, description) }
func number(name, description string) field  { return typed("number", name, description) }
func flag(name, description string) field    { return typed("boolean", name, description) }

func choice(name, description string, values ...string) field {
	f := text(name, description)
	for _, value := range values {
		f.schema.Enum = append(f.schema.Enum, value)
	}
	return f
}

func list(name, description string, item *jsonschema.Schema) field {
	f := typed("array", name, description)
	f.schema.Items = item
	return f
}

// object builds the schema of an object that accepts only the given fields, so a wrong
// name is an error instead of an argument without an effect.
func object(fields ...field) *jsonschema.Schema {
	schema := &jsonschema.Schema{
		Type:                 "object",
		Properties:           map[string]*jsonschema.Schema{},
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
	}
	for _, f := range fields {
		schema.Properties[f.name] = f.schema
		schema.PropertyOrder = append(schema.PropertyOrder, f.name)
		if f.required {
			schema.Required = append(schema.Required, f.name)
		}
	}
	return schema
}

func (t tool) definition() *mcp.Tool {
	destructive, openWorld := t.effect == destroys, t.effect == sends
	return &mcp.Tool{
		Name:        t.name,
		Title:       t.title,
		Description: t.description,
		InputSchema: object(t.fields...),
		Annotations: &mcp.ToolAnnotations{
			Title:           t.title,
			ReadOnlyHint:    t.effect == reads,
			DestructiveHint: &destructive,
			OpenWorldHint:   &openWorld,
		},
	}
}

// handler returns the function that checks the arguments and calls the route. A refusal is
// a result with an error mark, so the AI reads the reason and can correct the call.
func (t tool) handler(api http.Handler) (mcp.ToolHandler, error) {
	schema, err := object(t.fields...).Resolve(nil)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, call *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		arguments, err := readArguments(schema, call.Params.Arguments)
		if err != nil {
			return refusal("Invalid arguments: " + err.Error()), nil
		}
		req, err := t.request(ctx, arguments)
		if err != nil {
			return refusal("Invalid arguments: " + err.Error()), nil
		}
		identify(req, call.Extra.Header)

		rec := &answer{header: http.Header{}, status: http.StatusOK}
		api.ServeHTTP(rec, req)
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: rec.body.String()}},
			IsError: rec.status >= http.StatusBadRequest,
		}, nil
	}, nil
}

func refusal(reason string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: reason}}, IsError: true}
}

// readArguments checks the arguments and keeps each value as it was written, because a
// large number loses digits as a float.
func readArguments(schema *jsonschema.Resolved, raw json.RawMessage) (map[string]json.RawMessage, error) {
	// Clients leave out the arguments of a tool without fields, or send null.
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	var values any
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	if err := schema.Validate(values); err != nil {
		return nil, err
	}
	arguments := map[string]json.RawMessage{}
	return arguments, json.Unmarshal(raw, &arguments)
}

// plain returns a value as the text for a path, a query or a form.
func plain(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	return string(raw)
}

var placeholder = regexp.MustCompile(`\{[^}]+\}`)

// fillPath moves arguments into the placeholders of the path. An escaped value stays one
// part of the path, so it cannot name another route.
func fillPath(path string, arguments map[string]json.RawMessage) (string, error) {
	empty := ""
	path = placeholder.ReplaceAllStringFunc(path, func(match string) string {
		name := strings.Trim(match, "{}")
		value := plain(arguments[name])
		if value == "" {
			empty = name
		}
		delete(arguments, name)
		return url.PathEscape(value)
	})
	if empty != "" {
		return "", fmt.Errorf("%s must not be empty", empty)
	}
	return path, nil
}

// request builds the call of the route.
func (t tool) request(ctx context.Context, arguments map[string]json.RawMessage) (*http.Request, error) {
	template, defaults, _ := strings.Cut(t.path, "?")
	path, err := fillPath(template, arguments)
	if err != nil {
		return nil, err
	}
	query, err := url.ParseQuery(defaults)
	if err != nil {
		return nil, err
	}
	body, contentType := &bytes.Buffer{}, ""
	switch {
	case t.method == http.MethodGet || t.method == http.MethodDelete:
		for name, value := range arguments {
			query.Set(name, plain(value))
		}
	case t.form:
		contentType, err = writeForm(body, arguments)
	default:
		contentType = echo.MIMEApplicationJSON
		err = json.NewEncoder(body).Encode(arguments)
	}
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, t.method, path+"?"+query.Encode(), body)
	if err != nil {
		return nil, err
	}
	req.RequestURI = req.URL.RequestURI() // the request log reads it
	if contentType != "" {
		req.Header.Set(echo.HeaderContentType, contentType)
	}
	return req, nil
}

func writeForm(body *bytes.Buffer, arguments map[string]json.RawMessage) (contentType string, err error) {
	form := multipart.NewWriter(body)
	for name, value := range arguments {
		if err := form.WriteField(name, plain(value)); err != nil {
			return "", err
		}
	}
	return form.FormDataContentType(), form.Close()
}

// identify lets the route see the caller. It takes over only these headers: a cookie would
// turn the key into a login of the web UI, which may do more.
func identify(req *http.Request, caller http.Header) {
	req.Header.Set("X-API-Key", caller.Get("X-API-Key"))
	req.Header.Set("User-Agent", caller.Get("User-Agent"))
	// Both, because BEHIND_PROXY selects where the server reads the address.
	address := caller.Get(clientAddressHeader)
	req.Header.Set(echo.HeaderXRealIP, address)
	req.RemoteAddr = net.JoinHostPort(address, "0")
}

// answer keeps the answer of a route in memory.
type answer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *answer) Header() http.Header            { return a.header }
func (a *answer) WriteHeader(status int)         { a.status = status }
func (a *answer) Write(data []byte) (int, error) { return a.body.Write(data) }

// A send asks for more time. The handler of the server has already extended the deadline
// of the real connection.
func (a *answer) SetWriteDeadline(time.Time) error { return nil }
