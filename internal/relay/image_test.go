package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchImage(t *testing.T) {
	const png = "\x89PNG\r\n\x1a\nrest"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			io.WriteString(w, png)
		case "/big":
			io.WriteString(w, png+strings.Repeat("a", maxImage))
		case "/page":
			io.WriteString(w, "<html></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f, err := FetchImage(srv.Client(), srv.URL+"/ok")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(f.Reader); f.Name != "gambar.png" || string(b) != png {
		t.Fatalf("got %q %q", f.Name, b)
	}
	for _, p := range []string{"/big", "/page", "/missing"} {
		if _, err := FetchImage(srv.Client(), srv.URL+p); err == nil {
			t.Errorf("%s should be rejected", p)
		}
	}
}
