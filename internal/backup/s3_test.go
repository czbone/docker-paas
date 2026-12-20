package backup

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docker-paas/internal/validate"
)

func TestRepositoryURL(t *testing.T) {
	if got := RepositoryURL("https://s3.example.com", "bucket", "paas"); got != "s3:https://s3.example.com/bucket/paas" {
		t.Fatal(got)
	}
	if got := RepositoryURL("https://s3.example.com", "bucket", ""); got != "s3:https://s3.example.com/bucket" {
		t.Fatal(got)
	}
}

func TestSignedRequestBuilds(t *testing.T) {
	req, err := signedRequest(t.Context(), validate.DestinationInput{
		Endpoint:  "https://s3.example.com",
		Bucket:    "paas-backup",
		Region:    "us-east-1",
		AccessKey: "ak",
		SecretKey: "sk",
	}, "PUT", "probe", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Authorization") == "" {
		t.Fatal("missing signature")
	}
}

func TestS3TesterReadsWritesAndDeletes(t *testing.T) {
	objects := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/paas-backup/")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			body, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()
	err := S3Tester{Client: srv.Client()}.Test(t.Context(), validate.DestinationInput{
		Endpoint:  srv.URL,
		Bucket:    "paas-backup",
		Region:    "us-east-1",
		AccessKey: "ak",
		SecretKey: "sk",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 0 {
		t.Fatalf("probe left behind %+v", objects)
	}
}
