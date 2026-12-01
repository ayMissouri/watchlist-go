package meta

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newCollectionClient(t *testing.T) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /movie/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":671,"title":"Harry Potter and the Philosopher's Stone","release_date":"2001-11-16",
			"belongs_to_collection":{"id":1241,"name":"Harry Potter Collection","poster_path":"/hp.jpg","backdrop_path":"/hpb.jpg"}}`)
	})
	mux.HandleFunc("GET /collection/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "1241" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"id":1241,"name":"Harry Potter Collection","overview":"The boy who lived.","poster_path":"/hp.jpg",
			"parts":[
				{"id":672,"title":"Chamber of Secrets","release_date":"2002-11-13"},
				{"id":999,"title":"Untitled sequel","release_date":""},
				{"id":671,"title":"Philosopher's Stone","release_date":"2001-11-16","poster_path":"/p1.jpg"},
				{"id":672,"title":"Chamber of Secrets","release_date":"2002-11-13"}]}`)
	})
	mux.HandleFunc("GET /search/collection", func(w http.ResponseWriter, _ *http.Request) {
		var rows []string
		for i := range 10 {
			rows = append(rows, fmt.Sprintf(`{"id":%d,"name":"Collection %d"}`, i+1, i+1))
		}
		_, _ = io.WriteString(w, `{"results":[`+strings.Join(rows, ",")+`]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := newClient(srv.URL, "k", "US")
	c.httpClient = srv.Client()
	return c
}

func TestMovieDetailNamesItsCollection(t *testing.T) {
	c := newCollectionClient(t)
	m, err := c.MovieDetail(context.Background(), "671")
	if err != nil {
		t.Fatal(err)
	}
	if m.Collection == nil || m.Collection.ID != "1241" || m.Collection.Name != "Harry Potter Collection" ||
		m.Collection.Poster != imageBase+"w500/hp.jpg" || m.Collection.Parts != nil {
		t.Fatalf("collection = %+v", m.Collection)
	}
}

func TestCollectionPartsInReleaseOrder(t *testing.T) {
	c := newCollectionClient(t)
	col, err := c.Collection(context.Background(), 1241)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range col.Parts {
		ids = append(ids, p.ID)
	}
	// Oldest first, unreleased last, duplicates dropped.
	if got := strings.Join(ids, ","); got != "671,672,999" {
		t.Fatalf("parts = %s", got)
	}
	if col.Parts[0].ReleaseDate != "2001-11-16" || col.Parts[0].Type != "movie" || col.Parts[0].Year != "2001" {
		t.Errorf("first part = %+v", col.Parts[0])
	}
	if _, err := c.Collection(context.Background(), 5); err == nil {
		t.Error("an unknown collection should fail")
	}
}

func TestSearchCollectionsIsCapped(t *testing.T) {
	c := newCollectionClient(t)
	cols, err := c.SearchCollections(context.Background(), "harry potter")
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != maxCollectionResults || cols[0].Name != "Collection 1" || cols[0].Parts != nil {
		t.Fatalf("got %d: %+v", len(cols), cols)
	}
}
