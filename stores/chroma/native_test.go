package chroma

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/gabisonia/go-vectorstore/vectordata"
)

func TestNativeReadContract(t *testing.T) {
	const id = "313939d8-0101-4a0a-8000-000000000001"
	const base = "/api/v2/tenants/default_tenant/databases/default_database/collections"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case base + "/articles":
			fmt.Fprintf(w, `{"id":%q,"name":"articles","dimension":null,"configuration_json":{"hnsw":{"space":"cosine"}}}`, id)
		case base + "/" + id + "/get":
			var body struct{ IDs []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) != 1 {
				t.Error("invalid get request")
				w.WriteHeader(400)
				return
			}
			switch body.IDs[0] {
			case "article":
				fmt.Fprint(w, `{"ids":["article"],"documents":["example"],"metadatas":[{"sequence":9007199254740993,"other":null}],"embeddings":[[1,0]]}`)
			case "null-coordinate":
				fmt.Fprint(w, `{"ids":["null-coordinate"],"documents":["example"],"metadatas":[{}],"embeddings":[[1,null]]}`)
			case "short":
				fmt.Fprint(w, `{"ids":["short"],"documents":["example"],"metadatas":[{}],"embeddings":[[1]]}`)
			case "missing":
				fmt.Fprint(w, `{"ids":[]}`)
			default:
				fmt.Fprint(w, `{"ids":["other"]}`)
			}
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c, err := AttachNative(t.Context(), srv.URL, NativeSchema{Collection: "articles", Dimensions: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Get(t.Context(), "article")
	if err != nil || p.Metadata["sequence"] != json.Number("9007199254740993") || !slices.Equal(p.Embedding, []float32{1, 0}) {
		t.Fatalf("valid point: %+v, %v", p, err)
	}
	if p, err := c.Get(t.Context(), "null-coordinate"); !errors.Is(err, vectordata.ErrInvalidRecord) || p.ID != "" || p.Embedding != nil {
		t.Fatalf("null coordinate: %+v, %v", p, err)
	}
	if _, err := c.Get(t.Context(), "short"); !errors.Is(err, vectordata.ErrDimensionMismatch) {
		t.Fatalf("short embedding: %v", err)
	}
	if _, err = c.Get(t.Context(), "missing"); !errors.Is(err, vectordata.ErrNotFound) {
		t.Fatalf("missing record: %v", err)
	}
	if _, err = c.Get(t.Context(), "invalid"); !errors.Is(err, vectordata.ErrInvalidRecord) {
		t.Fatalf("invalid response: %v", err)
	}
	if err = c.Upsert(t.Context(), NativePoint{ID: "a", Embedding: []float32{1}}); !errors.Is(err, vectordata.ErrDimensionMismatch) {
		t.Fatalf("wrong dimensions: %v", err)
	}
}

func TestNativePointIDs(t *testing.T) {
	const valid = "café\uFFFD"
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"id":"313939d8-0101-4a0a-8000-000000000001","name":"articles","configuration_json":{"hnsw":{"space":"cosine"}}}`)
			return
		}
		requests.Add(1)
		var body struct{ IDs []string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) != 1 || body.IDs[0] != valid {
			t.Errorf("unexpected IDs %q, decode error %v", body.IDs, err)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	c, err := AttachNative(ctx, srv.URL, NativeSchema{Collection: "articles", Dimensions: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "café\xff", "café\xfe"} {
		_, getErr := c.Get(ctx, id)
		for op, err := range map[string]error{
			"get":    getErr,
			"upsert": c.Upsert(ctx, NativePoint{ID: id, Embedding: []float32{1, 0}}),
			"update": c.UpdateDocument(ctx, id, "text"),
			"delete": c.Delete(ctx, id),
		} {
			if !errors.Is(err, vectordata.ErrInvalidRecord) {
				t.Errorf("%s(%q) returned %v", op, id, err)
			}
		}
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("invalid IDs sent %d requests", got)
	}
	if err := c.Delete(ctx, valid); err != nil || requests.Load() != 1 {
		t.Fatalf("valid ID sent %d requests, error %v", requests.Load(), err)
	}
}
