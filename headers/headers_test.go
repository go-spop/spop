// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

package headers

import (
	"encoding"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected Headers
		err      error
	}{
		{
			"ShouldParse",
			"\x04host\x0bexample.com\x06cookie\x05a=b=c\x00\x00",
			Headers{{"host", "example.com"}, {"cookie", "a=b=c"}},
			nil,
		},
		{"ShouldParseRepeatedHeaders", "\x01a\x011\x01a\x012\x00\x00", Headers{{"a", "1"}, {"a", "2"}}, nil},
		{"ShouldParseEmptyValue", "\x01a\x00\x00\x00", Headers{{"a", ""}}, nil},
		{"ShouldParseNone", "\x00\x00", nil, nil},
		{
			"ShouldParseLongValue",
			"\x01a\xf0\x01" + strings.Repeat("v", 256) + "\x00\x00",
			Headers{{"a", strings.Repeat("v", 256)}},
			nil,
		},
		{"ShouldErrOnMissingEnd", "\x01a\x011", Headers{{"a", "1"}}, ErrTruncated},
		{"ShouldErrOnNothing", "", nil, ErrTruncated},
		{"ShouldErrOnHalfAnEnd", "\x01a\x011\x00", nil, ErrMalformed},
		{"ShouldErrOnMissingValue", "\x01a", nil, ErrMalformed},
		{"ShouldErrOnShortName", "\x05a", nil, ErrMalformed},
		{"ShouldErrOnShortValue", "\x01a\x021", nil, ErrMalformed},
		{"ShouldErrOnTruncatedLength", "\xff", nil, ErrMalformed},
		{"ShouldErrOnHugeLength", "\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01a", nil, ErrMalformed},
		{"ShouldErrOnValueWithoutName", "\x00\x011\x00\x00", nil, ErrMalformed},
		{"ShouldErrOnDataAfterEnd", "\x00\x00\x01a\x011", nil, ErrMalformed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := Parse([]byte(tc.have))

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestHeadersMarshalBinary(t *testing.T) {
	testCases := []struct {
		name     string
		have     Headers
		expected string
		err      error
	}{
		{
			"ShouldEncode",
			Headers{{"Remote-User", "john"}, {"Remote-Groups", "a,b"}},
			"\x0bRemote-User\x04john\x0dRemote-Groups\x03a,b\x00\x00",
			nil,
		},
		{"ShouldEncodeNone", nil, "\x00\x00", nil},
		{"ShouldEncodeEmptyValue", Headers{{"a", ""}}, "\x01a\x00\x00\x00", nil},
		{"ShouldEncodeUTF8", Headers{{"a", "é"}}, "\x01a\x02é\x00\x00", nil},
		{"ShouldRefuseEmptyName", Headers{{"", "v"}}, "", ErrInvalidName},
		{"ShouldRefuseNameWithColon", Headers{{"a:b", "v"}}, "", ErrInvalidName},
		{"ShouldRefuseNameWithSpace", Headers{{"a ", "v"}}, "", ErrInvalidName},
		{"ShouldRefuseLineBreak", Headers{{"a", "v\r\nRemote-User: admin"}}, "", ErrInvalidValue},
		{"ShouldRefuseLineFeed", Headers{{"a", "v\nb"}}, "", ErrInvalidValue},
		{"ShouldRefuseNull", Headers{{"a", "v\x00"}}, "", ErrInvalidValue},
		{"ShouldRefuseSpaceAround", Headers{{"a", " v"}}, "", ErrInvalidValue},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.have.MarshalBinary()

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.expected, string(actual))
		})
	}
}

func TestHeadersMarshalBinaryHidesValue(t *testing.T) {
	_, err := Headers{{"Authorization", "secret\n"}}.MarshalBinary()

	require.ErrorIs(t, err, ErrInvalidValue)
	assert.NotContains(t, err.Error(), "secret")
}

func TestNamesMarshalBinary(t *testing.T) {
	testCases := []struct {
		name     string
		have     []string
		expected string
		err      error
	}{
		{"ShouldEncode", []string{"Cookie", "Authorization"}, "\x06Cookie\x0dAuthorization\x00", nil},
		{"ShouldEncodeNone", nil, "\x00", nil},
		{"ShouldRefuseInvalidName", []string{"a\n"}, "", ErrInvalidName},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := Names(tc.have).MarshalBinary()

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.expected, string(actual))
		})
	}
}

func TestHeadersAppendBinary(t *testing.T) {
	testCases := []struct {
		name     string
		have     encoding.BinaryAppender
		expected string
		err      error
	}{
		{"ShouldAppendHeaders", Headers{{"a", "b"}}, "\xaa\x01a\x01b\x00\x00", nil},
		{"ShouldAppendNoHeaders", Headers(nil), "\xaa\x00\x00", nil},
		{"ShouldNotAppendInvalidHeaders", Headers{{"a", "b"}, {"c", "d\n"}}, "", ErrInvalidValue},
		{"ShouldAppendNames", Names{"a", "bc"}, "\xaa\x01a\x02bc\x00", nil},
		{"ShouldAppendNoNames", Names(nil), "\xaa\x00", nil},
		{"ShouldNotAppendInvalidNames", Names{"a", "b c"}, "", ErrInvalidName},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.have.AppendBinary([]byte{0xaa})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.expected, string(actual))
		})
	}
}

func TestHeadersUnmarshalBinary(t *testing.T) {
	before := Headers{{"before", "1"}}

	testCases := []struct {
		name     string
		have     string
		expected Headers
		err      error
	}{
		{"ShouldReplaceHeaders", "\x01a\x01b\x00\x00", Headers{{"a", "b"}}, nil},
		{"ShouldReplaceWithNone", "\x00\x00", nil, nil},
		{"ShouldReplaceWithTruncated", "\x01a\x01b", Headers{{"a", "b"}}, ErrTruncated},
		{"ShouldKeepHeadersWhenMalformed", "\x01a\x01b\x00\x01c", before, ErrMalformed},
		{"ShouldKeepHeadersWhenCutShort", "\x01a\x05b", before, ErrMalformed},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := slices.Clone(before)

			require.ErrorIs(t, actual.UnmarshalBinary([]byte(tc.have)), tc.err)
			assert.Equal(t, tc.expected, actual)

			parsed, err := Parse([]byte(tc.have))

			require.ErrorIs(t, err, tc.err)

			if tc.err == nil || tc.err == ErrTruncated {
				assert.Equal(t, tc.expected, parsed)
			} else {
				assert.Nil(t, parsed)
			}
		})
	}
}

func TestHeadersAll(t *testing.T) {
	have := Headers{{"cookie", "a=1"}, {"Cookie", "b=2"}, {"host", "example.com"}}

	testCases := []struct {
		name     string
		have     int
		expected []Header
	}{
		{"ShouldYieldAllInOrder", 3, have},
		{"ShouldStopWhenAsked", 2, have[:2]},
		{"ShouldStopAtFirst", 1, have[:1]},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var actual []Header

			for name, value := range have.All() {
				if actual = append(actual, Header{name, value}); len(actual) == tc.have {
					break
				}
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestHeadersLookup(t *testing.T) {
	have := Headers{{"cookie", "a=1"}, {"Cookie", "b=2"}, {"host", "example.com"}}

	assert.Equal(t, "a=1", have.Get("COOKIE"))
	assert.Equal(t, []string{"a=1", "b=2"}, have.Values("Cookie"))
	assert.Empty(t, have.Get("authorization"))
	assert.Nil(t, have.Values("authorization"))

	have.Set("cookie", "c=3")
	assert.Equal(t, Headers{{"host", "example.com"}, {"cookie", "c=3"}}, have)

	have.Del("HOST")
	assert.Equal(t, Headers{{"cookie", "c=3"}}, have)
}

func TestHeadersLookupOtherLetters(t *testing.T) {
	testCases := []struct {
		name  string
		have  string
		other string
	}{
		{"ShouldNotMatchKelvinSign", "coo\u212aie", "cookie"},
		{"ShouldNotMatchLongS", "ho\u017ft", "host"},
		{"ShouldNotMatchOtherCaseOfSameLength", "x-\u00c9", "x-\u00e9"},
		{"ShouldNotMatchSymbolsAroundLetters", "x-@[", "x-`{"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := Headers{{tc.have, "a"}}

			assert.Empty(t, have.Get(tc.other))
			assert.Nil(t, have.Values(tc.other))

			have.Del(tc.other)
			assert.Equal(t, Headers{{tc.have, "a"}}, have)

			assert.Equal(t, "a", have.Get(tc.have))
		})
	}
}

func TestHeadersHTTP(t *testing.T) {
	have := http.Header{"Set-Cookie": {"a=1", "b=2"}, "Location": {"/"}}

	actual := FromHTTP(have)

	assert.Equal(t, Headers{{"Location", "/"}, {"Set-Cookie", "a=1"}, {"Set-Cookie", "b=2"}}, actual)
	assert.Equal(t, have, actual.HTTP())
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("\x04host\x0bexample.com\x00\x00"))
	f.Add([]byte("\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01a"))

	f.Fuzz(func(t *testing.T, data []byte) {
		have, err := Parse(data)
		if err != nil {
			return
		}

		encoded, err := have.MarshalBinary()
		if err != nil {
			return
		}

		actual, err := Parse(encoded)
		require.NoError(t, err)
		assert.Equal(t, have, actual)
	})
}
