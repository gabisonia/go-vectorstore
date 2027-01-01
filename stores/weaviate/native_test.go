package weaviate

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/gabisonia/go-vectorstore/vectordata"
	"github.com/google/uuid"
)

const articleSchema = `{"class":"Article","properties":[{"name":"body","dataType":["text"]}],"vectorConfig":{"direction":{"vectorizer":{"none":{}},"vectorIndexType":"flat","vectorIndexConfig":{"distance":"cosine"}}}}`

func TestUpsertAcknowledgement(t *testing.T) {
	id := uuid.MustParse("313939d8-0101-4a0a-8000-000000000001")
	for _, tc := range []struct {
		name, body       string
		code             int
		success, unknown bool
	}{
		{"confirmed", fmt.Sprintf(`[{"id":%q,"result":{"status":"SUCCESS"}}]`, id), 200, true, false},
		{"object rejected", fmt.Sprintf(`[{"id":%q,"result":{"status":"FAILED","errors":{"error":[{"message":"invalid vector"}]}}}]`, id), 200, false, false},
		{"forbidden", "", 403, false, false},
		{"wrong ID", `[{"id":"313939d8-0101-4a0a-8000-000000000002","result":{"status":"SUCCESS"}}]`, 200, false, true},
		{"no receipt", "[]", 200, false, true},
		{"partial reply", "[", 200, false, true},
		{"server failure", "", 503, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/schema/Article":
					fmt.Fprint(w, articleSchema)
				case "/v1/batch/objects":
					writes.Add(1)
					w.WriteHeader(tc.code)
					fmt.Fprint(w, tc.body)
				default:
					t.Errorf("unexpected request %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			c, err := AttachNative(t.Context(), srv.URL, NativeSchema{Class: "Article", Text: "body", Vector: "direction", Dimensions: 2}, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = c.Upsert(t.Context(), NativePoint{ID: id, Text: "test", Vector: []float32{1, 0}})
			if (err == nil) != tc.success || errors.Is(err, ErrNativeOutcomeUnknown) != tc.unknown || writes.Load() != 1 {
				t.Fatalf("writes=%d err=%v", writes.Load(), err)
			}
		})
	}
}

func TestGetNamedVector(t *testing.T) {
	id := uuid.MustParse("313939d8-0101-4a0a-8000-000000000001")
	for _, tc := range []struct {
		name, vector string
		want         error
	}{
		{"null coordinate", "[null,1]", vectordata.ErrInvalidRecord},
		{"numeric zero", "[0,1]", nil},
		{"short vector", "[1]", vectordata.ErrDimensionMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/schema/Article" {
					fmt.Fprint(w, articleSchema)
					return
				}
				fmt.Fprintf(w, `{"id":%q,"properties":{"body":"article"},"vectors":{"direction":%s}}`, id, tc.vector)
			}))
			defer srv.Close()
			c, err := AttachNative(t.Context(), srv.URL, NativeSchema{Class: "Article", Text: "body", Vector: "direction", Dimensions: 2}, nil)
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.Get(t.Context(), id)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %+v, %v, want %v", p, err, tc.want)
			}
			if err == nil && (p.ID != id || p.Text != "article" || !slices.Equal(p.Vector, []float32{0, 1})) {
				t.Fatalf("unexpected point: %+v", p)
			}
			if err != nil && (p.ID != uuid.Nil || p.Text != "" || p.Vector != nil) {
				t.Fatalf("partial point on error: %+v", p)
			}
		})
	}
}
