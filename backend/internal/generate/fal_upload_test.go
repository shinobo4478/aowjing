package generate

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFalUpload(t *testing.T) {
	var gotBytes, gotType, gotAuthInit, gotAuthPut, gotInitBody string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/storage/upload/initiate":
			if r.URL.Query().Get("storage_type") != "fal-cdn-v3" {
				http.Error(w, "bad storage_type", http.StatusBadRequest)
				return
			}
			gotAuthInit = r.Header.Get("Authorization")
			b, _ := io.ReadAll(r.Body)
			gotInitBody = string(b)
			_, _ = w.Write([]byte(`{"file_url":"https://cdn.example/files/voice.mp3","upload_url":"` + srv.URL + `/put/abc"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put/abc":
			gotAuthPut = r.Header.Get("Authorization")
			gotType = r.Header.Get("Content-Type")
			b, _ := io.ReadAll(r.Body)
			gotBytes = string(b)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := newFalClient("secret")
	c.restBase = srv.URL
	url, err := c.upload(context.Background(), "voice.mp3", "audio/mpeg", []byte("ID3-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://cdn.example/files/voice.mp3" {
		t.Errorf("url = %q", url)
	}
	if gotAuthInit != "Key secret" {
		t.Errorf("initiate Authorization = %q, want the key", gotAuthInit)
	}
	if gotAuthPut != "" {
		t.Errorf("the key must not be sent to the upload address, got %q", gotAuthPut)
	}
	if gotBytes != "ID3-bytes" || gotType != "audio/mpeg" {
		t.Errorf("PUT got %q as %q", gotBytes, gotType)
	}
	if !strings.Contains(gotInitBody, `"file_name":"voice.mp3"`) || !strings.Contains(gotInitBody, `"content_type":"audio/mpeg"`) {
		t.Errorf("initiate body = %s", gotInitBody)
	}
}

func TestFalUploadErrors(t *testing.T) {
	// initiate refused
	refuse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer refuse.Close()
	c := newFalClient("k")
	c.restBase = refuse.URL
	if _, err := c.upload(context.Background(), "v.mp3", "audio/mpeg", []byte("x")); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("want an error naming 401, got %v", err)
	}

	// the PUT fails
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"file_url":"https://cdn.example/f","upload_url":"` + srv.URL + `/put"}`))
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c.restBase = srv.URL
	if _, err := c.upload(context.Background(), "v.mp3", "audio/mpeg", []byte("x")); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want an error naming 500, got %v", err)
	}
}

func TestAudioExt(t *testing.T) {
	for in, want := range map[string]string{"audio/mpeg": ".mp3", "audio/wav": ".wav", "audio/ogg": ""} {
		if got := audioExt(in); got != want {
			t.Errorf("audioExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeDataURI(t *testing.T) {
	ct, data, ok := decodeDataURI("data:image/jpeg;base64,/9j/4AAQ")
	if !ok || ct != "image/jpeg" || len(data) == 0 || data[0] != 0xff || data[1] != 0xd8 {
		t.Errorf("got %q %v %v", ct, data, ok)
	}
	for _, bad := range []string{"https://example.com/a.jpg", "data:image/png,rawtext", "data:image/png;base64,@@@", ""} {
		if _, _, ok := decodeDataURI(bad); ok {
			t.Errorf("%q should not decode", bad)
		}
	}
}

func TestImageExt(t *testing.T) {
	for in, want := range map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ""} {
		if got := imageExt(in); got != want {
			t.Errorf("imageExt(%q) = %q, want %q", in, got, want)
		}
	}
}
