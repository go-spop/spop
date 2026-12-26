// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package headers

import (
	"encoding"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strings"

	"github.com/go-spop/spop/internal/varint"
)

// Header is one header field.
type Header struct {
	Name  string
	Value string
}

// Headers is a list of header fields, in the order of the message. Names are
// compared without regard to case. HAProxy sends them in lower case.
type Headers []Header

// Names is a list of the names of header fields, which is what del-headers-bin of
// HAProxy takes. With "-m beg" and the other methods of matching, they are the
// parts to look for.
type Names []string

// Parse decodes the value of req.hdrs_bin or res.hdrs_bin.
//
// It returns ErrTruncated if the end of the list is missing, together with the
// headers that are there. An agent that decides about access must not use those: a
// header it doesn't see may be one that the backend does.
//
// The value of the argument is nil instead of a []byte if HAProxy couldn't fetch
// the headers.
func Parse(data []byte) (Headers, error) {
	var headers Headers

	err := headers.UnmarshalBinary(data)

	return headers, err
}

// UnmarshalBinary replaces the headers with those of data, as Parse does. It leaves
// them as they are if it returns another error than ErrTruncated.
func (h *Headers) UnmarshalBinary(data []byte) error {
	var headers Headers

	for len(data) > 0 {
		name, rest, err := parseString(data)
		if err != nil {
			return err
		}

		value, rest, err := parseString(rest)
		if err != nil {
			return err
		}

		data = rest

		if name != "" {
			headers = append(headers, Header{Name: name, Value: value})

			continue
		}

		if value != "" || len(data) > 0 {
			return ErrMalformed
		}

		*h = headers

		return nil
	}

	*h = headers

	return ErrTruncated
}

// FromHTTP returns the headers of h, sorted by name.
func FromHTTP(h http.Header) Headers {
	names := make([]string, 0, len(h))

	for name := range h {
		names = append(names, name)
	}

	slices.Sort(names)

	headers := make(Headers, 0, len(h))

	for _, name := range names {
		for _, value := range h[name] {
			headers.Add(name, value)
		}
	}

	return headers
}

// HTTP returns the headers with their names in the canonical form of [net/http].
func (h Headers) HTTP() http.Header {
	header := make(http.Header, len(h))

	for _, field := range h {
		header.Add(field.Name, field.Value)
	}

	return header
}

// All returns the name and the value of each header, in the order of the message.
func (h Headers) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, field := range h {
			if !yield(field.Name, field.Value) {
				return
			}
		}
	}
}

// Get returns the value of the first header called name, or an empty string.
//
// A client can send a header more than once. Use Values where it matters that
// there is only one.
func (h Headers) Get(name string) string {
	for _, field := range h {
		if sameName(field.Name, name) {
			return field.Value
		}
	}

	return ""
}

// Values returns the values of all headers called name.
func (h Headers) Values(name string) []string {
	var values []string

	for _, field := range h {
		if sameName(field.Name, name) {
			values = append(values, field.Value)
		}
	}

	return values
}

// Add appends a header.
func (h *Headers) Add(name, value string) {
	*h = append(*h, Header{Name: name, Value: value})
}

// Set replaces all headers called name with one.
func (h *Headers) Set(name, value string) {
	h.Del(name)
	h.Add(name, value)
}

// Del removes all headers called name.
func (h *Headers) Del(name string) {
	*h = slices.DeleteFunc(*h, func(field Header) bool { return sameName(field.Name, name) })
}

// MarshalBinary encodes the list for set-headers-bin and add-headers-bin of HAProxy.
//
// With set-headers-bin only the last of several headers with the same name is
// left, since each of them replaces those before it. Use add-headers-bin for
// Set-Cookie.
//
// WARNING: HAProxy doesn't check these headers, and its manual warns that invalid
// ones can lead to request smuggling. MarshalBinary therefore returns ErrInvalidName
// or ErrInvalidValue instead of encoding one. It can't tell whether a valid header
// is a wise one, such as Host.
//
// HAProxy leaves out Connection, Content-Length, Expect, Keep-Alive,
// Proxy-Authenticate, Proxy-Authorization, Proxy-Connection, Trailer,
// Transfer-Encoding and Upgrade without an error. Of these, set-header can change
// those that are for authentication.
func (h Headers) MarshalBinary() ([]byte, error) {
	return h.AppendBinary(nil)
}

// AppendBinary appends to buf what MarshalBinary returns. It returns nil with an
// error.
func (h Headers) AppendBinary(buf []byte) ([]byte, error) {
	for _, field := range h {
		if !ValidName(field.Name) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidName, field.Name)
		}

		if !ValidValue(field.Value) {
			// The value may be a credential, so it isn't in the error.
			return nil, fmt.Errorf("%w: %s", ErrInvalidValue, field.Name)
		}

		buf = appendString(buf, field.Name)
		buf = appendString(buf, field.Value)
	}

	return append(buf, 0x00, 0x00), nil
}

// MarshalBinary encodes the names for del-headers-bin of HAProxy, which takes a list
// without values that ends with one empty string. It returns ErrInvalidName
// instead of encoding a name that can't be one.
func (n Names) MarshalBinary() ([]byte, error) {
	return n.AppendBinary(nil)
}

// AppendBinary appends to buf what MarshalBinary returns. It returns nil with an
// error.
func (n Names) AppendBinary(buf []byte) ([]byte, error) {
	for _, name := range n {
		if !ValidName(name) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidName, name)
		}

		buf = appendString(buf, name)
	}

	return append(buf, 0x00), nil
}

// ValidName reports whether name is a token of RFC 9110 section 5.6.2.
func ValidName(name string) bool {
	for i := range len(name) {
		c := name[i]

		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case strings.IndexByte(nameSymbols, c) >= 0:
		default:
			return false
		}
	}

	return name != ""
}

// ValidValue reports whether value can be that of a header according to RFC 9110
// section 5.5: it has no control characters other than tabs, in particular no line
// breaks, and no space around it.
//
// MarshalBinary checks this. In a variable that is put in a header with set-header, HAProxy
// encodes line breaks as %0D and %0A if the rule has %[var(...)], so they can't add
// headers there, but the value is not what the agent meant.
func ValidValue(value string) bool {
	for i := range len(value) {
		if c := value[i]; c < ' ' && c != '\t' || c == 0x7F {
			return false
		}
	}

	return strings.Trim(value, " \t") == value
}

// sameName compares without regard to the case of ASCII letters, which are the only
// ones a name can have. [strings.EqualFold] also takes others for the same, such as the
// Kelvin sign for a k.
func sameName(a, b string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range len(a) {
		if lower(a[i]) != lower(b[i]) {
			return false
		}
	}

	return true
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}

	return c
}

func appendString(buf []byte, s string) []byte {
	buf = varint.AppendUvarint(buf, uint64(len(s)))

	return append(buf, s...)
}

func parseString(data []byte) (s string, rest []byte, err error) {
	size, n := varint.Uvarint(data)
	if n < 0 || size > uint64(len(data)-n) { //nolint:gosec
		return "", nil, ErrMalformed
	}

	data = data[n:]

	return string(data[:size]), data[size:], nil
}

var (
	_ encoding.BinaryMarshaler   = Headers(nil)
	_ encoding.BinaryAppender    = Headers(nil)
	_ encoding.BinaryUnmarshaler = (*Headers)(nil)
	_ encoding.BinaryMarshaler   = Names(nil)
	_ encoding.BinaryAppender    = Names(nil)
)
