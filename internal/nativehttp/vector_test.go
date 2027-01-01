package nativehttp

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/gabisonia/go-vectorstore/vectordata"
)

func TestDecodeVector(t *testing.T) {
	for _, raw := range []string{"null", "[null,1]", "[1, null, 2]", "[1,null]", `[1,"2"]`, "[1,1e99]"} {
		if v, err := DecodeVector(json.RawMessage(raw)); !errors.Is(err, vectordata.ErrInvalidRecord) || v != nil {
			t.Errorf("DecodeVector(%s) = %v, %v", raw, v, err)
		}
	}
	v, err := DecodeVector(json.RawMessage(`[0, -1.25, 2e-2]`))
	if err != nil || !slices.Equal(v, []float32{0, -1.25, 0.02}) {
		t.Fatalf("numeric coordinates: %v, %v", v, err)
	}
}
