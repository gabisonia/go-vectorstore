package nativehttp

import (
	"bytes"
	"encoding/json"

	"github.com/gabisonia/go-vectorstore/vectordata"
)

// DecodeVector decodes one dense JSON vector. The adapter checks dimensions
// and metric constraints against its schema after decoding.
func DecodeVector(raw json.RawMessage) ([]float32, error) {
	// A numeric array cannot contain the literal null. Check only the vector
	// because encoding/json silently decodes null into a float32 as zero.
	var vector []float32
	if bytes.Contains(raw, []byte("null")) || json.Unmarshal(raw, &vector) != nil {
		return nil, vectordata.ErrInvalidRecord
	}
	return vector, nil
}
