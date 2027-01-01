package nativehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDecodeResponse(t *testing.T) {
	const number = "9007199254740993"
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"at limit", number + " \n", true},
		{"too much whitespace", number + "   ", false},
		{"extra value beyond limit", number + "  1", false},
		{"extra value", "{} null", false},
		{"garbage", "{} !", false},
		{"truncated", "{", false},
		{"empty", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out any
			err := decodeResponse(strings.NewReader(tc.body), &out, int64(len(number)+2))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, got %v", tc.valid, err)
			}
			if tc.valid && out != json.Number(number) {
				t.Fatalf("lost number precision: %T %v", out, out)
			}
		})
	}
}

func TestDecodeResponsePreservesReadErrorAfterValue(t *testing.T) {
	body := io.MultiReader(strings.NewReader("{}"), iotest.ErrReader(context.Canceled))
	if err := decodeResponse(body, &struct{}{}, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}
