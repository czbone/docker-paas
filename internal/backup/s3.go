package backup

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"docker-paas/internal/validate"
)

// Tester checks that a destination bucket can be written, read, and deleted.
type Tester interface {
	Test(ctx context.Context, dest validate.DestinationInput) error
}

// S3Tester talks to S3-compatible storage with path-style requests.
type S3Tester struct {
	Client *http.Client
}

// Test writes, reads, and deletes a probe object.
func (t S3Tester) Test(ctx context.Context, dest validate.DestinationInput) error {
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	key := strings.Trim(dest.Prefix+"/docker-paas-probe", "/")
	body := []byte("docker-paas-probe")
	if err := t.do(ctx, client, dest, http.MethodPut, key, body); err != nil {
		return err
	}
	got, err := t.get(ctx, client, dest, key)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, body) {
		return fmt.Errorf("probe mismatch")
	}
	return t.do(ctx, client, dest, http.MethodDelete, key, nil)
}

func (t S3Tester) get(ctx context.Context, client *http.Client, dest validate.DestinationInput, key string) ([]byte, error) {
	req, err := signedRequest(ctx, dest, http.MethodGet, key, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 get %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1024))
}

func (t S3Tester) do(ctx context.Context, client *http.Client, dest validate.DestinationInput, method, key string, body []byte) error {
	req, err := signedRequest(ctx, dest, method, key, body)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("s3 %s %d", method, resp.StatusCode)
	}
	return nil
}

func signedRequest(ctx context.Context, dest validate.DestinationInput, method, key string, body []byte) (*http.Request, error) {
	endpoint, err := url.Parse(dest.Endpoint)
	if err != nil {
		return nil, err
	}
	path := "/" + dest.Bucket + "/" + key
	target := dest.Endpoint + path
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	payloadHash := sha256Hex(body)
	req.Header.Set("Host", endpoint.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if dest.Region == "" {
		dest.Region = "us-east-1"
	}
	canonicalHeaders := "host:" + endpoint.Host + "\n" + "x-amz-content-sha256:" + payloadHash + "\n" + "x-amz-date:" + amzDate + "\n"
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonical := method + "\n" + path + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	scope := date + "/" + dest.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	signingKey := aws4Key(dest.SecretKey, date, dest.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+dest.AccessKey+"/"+scope+", SignedHeaders="+signedHeaders+", Signature="+signature)
	return req, nil
}

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func aws4Key(secret, date, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), date)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

// RepositoryURL builds the restic S3 repository URL.
func RepositoryURL(endpoint, bucket, prefix string) string {
	base := "s3:" + strings.TrimRight(endpoint, "/") + "/" + bucket
	if prefix != "" {
		return base + "/" + prefix
	}
	return base
}
