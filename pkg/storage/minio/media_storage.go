package minio_storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	storage_interfaces "github.com/wamux-dev/wamux/pkg/storage/interfaces"
)

// ErrObjectConflict means an object already exists at the target key with
// different metadata (size or content type). The store refuses to overwrite it
// while reconciling an ambiguous PUT.
var ErrObjectConflict = errors.New("an object already exists at the media key with different metadata")

const (
	// reconcileTimeout bounds the HEAD verification and URL signing after a PUT
	// error so a lost response cannot hang the caller indefinitely.
	reconcileTimeout = 10 * time.Second
	// retryTimeout bounds a conditional retry when the request context itself
	// already hit its deadline (the first attempt may still have committed).
	retryTimeout = 2 * time.Minute
)

// objectClient is the subset of *minio.Client used by the store, allowing fake
// S3 clients in tests without a MinIO server.
type objectClient interface {
	PutObject(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, opts minio.PutObjectOptions) (minio.UploadInfo, error)
	StatObject(ctx context.Context, bucketName, objectName string, opts minio.StatObjectOptions) (minio.ObjectInfo, error)
	PresignedGetObject(ctx context.Context, bucketName, objectName string, expires time.Duration, reqParams url.Values) (*url.URL, error)
	RemoveObject(ctx context.Context, bucketName, objectName string, opts minio.RemoveObjectOptions) error
}

type MinioMediaStorage struct {
	client     objectClient
	bucketName string
	baseURL    string
	// publicURL, when set, is a CDN/public base URL returned instead of a
	// presigned URL (the bucket is expected to be publicly readable).
	publicURL string
}

// Options configures an S3-compatible media store.
type Options struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
	PathStyle bool
	PublicURL string
	// PublicRead grants public s3:GetObject on the bucket. Off by default: media
	// URLs are presigned and expire. Only enable it (or configure PublicURL) when
	// a CDN or public bucket is intended.
	PublicRead bool
	// SkipBucketPolicy leaves the bucket policy untouched (useful for providers
	// that reject SetBucketPolicy). PublicRead is ignored when this is set.
	SkipBucketPolicy bool
	// SSRFGuard, when set, validates the endpoint on every dial. Per-instance S3
	// endpoints are tenant-configured, so the caller passes ssrf.Integrations()
	// there. The global operator-configured MinIO leaves it nil.
	SSRFGuard *ssrf.Guard
}

// appliesPublicPolicy reports whether the constructor may grant public read.
// Presigned URLs are the default; a public policy is an explicit opt-in and can
// still be suppressed with SkipBucketPolicy.
func appliesPublicPolicy(o Options) bool {
	return o.PublicRead && !o.SkipBucketPolicy
}

func setBucketPolicy(client *minio.Client, bucketName string) error {
	policy := `{
		"Version": "2012-10-17",
		"Statement": [
			{
				"Effect": "Allow",
				"Principal": "*",
				"Action": ["s3:GetObject"],
				"Resource": ["arn:aws:s3:::` + bucketName + `/*"]
			}
		]
	}`

	return client.SetBucketPolicy(context.Background(), bucketName, policy)
}

// generateFilePath creates a simple media folder structure
// Format: wamux-medias/{filename}
func generateFilePath(fileName string) string {
	return fmt.Sprintf("wamux-medias/%s", fileName)
}

// resolveFilePath determines if the input is a full path or just a filename
// If it's just a filename, it assumes it's in the wamux-medias folder
// If it's a full path, it returns it as-is
func (m *MinioMediaStorage) resolveFilePath(_ context.Context, fileNameOrPath string) (string, error) {
	// If the input already contains path separators, assume it's a full path
	if strings.Contains(fileNameOrPath, "/") {
		return fileNameOrPath, nil
	}

	// If it's just a filename, assume it's in the wamux-medias folder
	return fmt.Sprintf("wamux-medias/%s", fileNameOrPath), nil
}

// NewMinioMediaStorageWithOptions builds a store from an explicit Options. It
// is the constructor the per-instance S3 path uses.
func NewMinioMediaStorageWithOptions(o Options) (storage_interfaces.MediaStorage, error) {
	if o.Endpoint == "" || o.Bucket == "" {
		return nil, fmt.Errorf("S3 endpoint and bucket are required")
	}

	var transport http.RoundTripper
	if o.SSRFGuard != nil {
		transport = o.SSRFGuard.Transport()
	}
	client, err := minio.New(o.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
		Secure:       o.UseSSL,
		Region:       o.Region,
		BucketLookup: bucketLookup(o.PathStyle),
		Transport:    transport,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create MinIO client: %w", err)
	}

	if err := ensureBucket(client, o.Bucket, o.Region); err != nil {
		// Credentials scoped to one bucket often cannot list or create buckets, and
		// uploads still work for them. A real problem surfaces on the first upload.
		fmt.Printf("Warning: could not confirm the bucket exists: %v\n", err)
	}

	if appliesPublicPolicy(o) {
		if err := setBucketPolicy(client, o.Bucket); err != nil {
			// Some providers (like Backblaze B2) don't support SetBucketPolicy.
			// Files can still be served via presigned or public URLs.
			fmt.Printf("Warning: Failed to set bucket policy (provider may not support it): %v\n", err)
		}
	}

	scheme := "https"
	if !o.UseSSL {
		scheme = "http"
	}
	baseURL := fmt.Sprintf("%s://%s/%s", scheme, o.Endpoint, o.Bucket)

	return &MinioMediaStorage{
		client:     client,
		bucketName: o.Bucket,
		baseURL:    baseURL,
		publicURL:  strings.TrimRight(o.PublicURL, "/"),
	}, nil
}

// ensureBucket creates the bucket on a fresh server, so a new install has nothing to
// prepare by hand.
func ensureBucket(client *minio.Client, bucket, region string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil || exists {
		return err
	}
	return client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{Region: region})
}

func bucketLookup(pathStyle bool) minio.BucketLookupType {
	if pathStyle {
		return minio.BucketLookupPath
	}
	return minio.BucketLookupAuto
}

// NormalizeEndpoint splits an S3 endpoint into the host:port minio-go expects
// and whether TLS should be used. A scheme (http:// / https://) wins; with no
// scheme, TLS is off (matching the global MinIO config's default).
func NormalizeEndpoint(raw string) (endpoint string, useSSL bool) {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "https://"):
		return strings.TrimRight(strings.TrimPrefix(raw, "https://"), "/"), true
	case strings.HasPrefix(raw, "http://"):
		return strings.TrimRight(strings.TrimPrefix(raw, "http://"), "/"), false
	default:
		return strings.TrimRight(raw, "/"), false
	}
}

// TestConnection verifies the endpoint and bucket are reachable with the given
// credentials. It performs no writes.
func TestConnection(o Options) error {
	if o.Endpoint == "" || o.Bucket == "" {
		return fmt.Errorf("S3 endpoint and bucket are required")
	}
	var transport http.RoundTripper
	if o.SSRFGuard != nil {
		transport = o.SSRFGuard.Transport()
	}
	client, err := minio.New(o.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
		Secure:       o.UseSSL,
		Region:       o.Region,
		BucketLookup: bucketLookup(o.PathStyle),
		Transport:    transport,
	})
	if err != nil {
		return fmt.Errorf("failed to create MinIO client: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	exists, err := client.BucketExists(ctx, o.Bucket)
	if err != nil {
		return fmt.Errorf("failed to reach bucket %q: %w", o.Bucket, err)
	}
	if !exists {
		return fmt.Errorf("bucket %q does not exist", o.Bucket)
	}
	return nil
}

// uploadPartSize keeps a multipart upload's buffer small. minio-go otherwise sizes
// parts for the largest possible object.
const uploadPartSize = 16 << 20

func (m *MinioMediaStorage) Store(ctx context.Context, data []byte, fileName string, contentType string) (string, error) {
	return m.StoreReader(ctx, bytes.NewReader(data), int64(len(data)), fileName, contentType)
}

func (m *MinioMediaStorage) StoreReader(ctx context.Context, r io.Reader, size int64, fileName string, contentType string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// Generate organized file path
	filePath := generateFilePath(fileName)

	// Remember where the reader started so an ambiguous failure can retry a
	// seekable stream (file/bytes.Reader) from the same position without
	// buffering the whole upload in memory.
	startOffset := int64(-1)
	seeker, canSeek := r.(io.Seeker)
	if canSeek {
		if off, err := seeker.Seek(0, io.SeekCurrent); err == nil {
			startOffset = off
		} else {
			canSeek = false
		}
	}

	opts := minio.PutObjectOptions{
		ContentType: contentType,
		PartSize:    uploadPartSize,
		NumThreads:  1,
	}
	if _, err := m.client.PutObject(ctx, m.bucketName, filePath, r, size, opts); err != nil {
		if recErr := m.reconcilePut(ctx, filePath, r, seeker, canSeek, startOffset, size, contentType, opts, err); recErr != nil {
			return "", recErr
		}
	}

	// A custom public URL (CDN) bypasses presigning. A reconciled upload after a
	// request timeout may have an already-canceled context; presigning is local,
	// so detached context is safe there.
	urlCtx := ctx
	if urlCtx.Err() != nil {
		urlCtx = context.WithoutCancel(ctx)
	}
	return m.urlFor(urlCtx, filePath)
}

// reconcilePut verifies an ambiguous PUT with HEAD. If the object committed
// despite the lost response it succeeds without retrying; if a different
// object already occupies the key it refuses to overwrite; and only when the
// key is confirmed absent does it retry with If-None-Match: "*" so a race
// cannot overwrite a concurrent writer.
func (m *MinioMediaStorage) reconcilePut(
	ctx context.Context,
	filePath string,
	r io.Reader,
	seeker io.Seeker,
	canSeek bool,
	startOffset int64,
	size int64,
	contentType string,
	opts minio.PutObjectOptions,
	putErr error,
) error {
	info, statErr := m.statReconciled(ctx, filePath)
	if statErr == nil {
		if objectMatches(info, size, contentType) {
			return nil
		}
		return fmt.Errorf("%w: %s (size %d, content-type %q)", ErrObjectConflict, filePath, info.Size, info.ContentType)
	}
	if !isObjectNotFound(statErr) {
		return fmt.Errorf("failed to store object: %w (HEAD reconciliation failed: %v)", putErr, statErr)
	}
	if !isAmbiguousPutError(putErr) {
		return fmt.Errorf("failed to store object: %w", putErr)
	}
	if !canSeek || startOffset < 0 {
		return fmt.Errorf("failed to store object: %w (reader is not seekable; not retried after ambiguous failure)", putErr)
	}

	retryCtx := ctx
	var cancel context.CancelFunc
	if ctx.Err() != nil {
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("failed to store object: %w", putErr)
		}
		retryCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), retryTimeout)
		defer cancel()
	}
	if _, err := seeker.Seek(startOffset, io.SeekStart); err != nil {
		return fmt.Errorf("failed to store object: %w (could not rewind upload for retry: %v)", putErr, err)
	}

	retryOpts := opts
	// S3 conditional write: the retry fails with 412 if another writer created
	// the key in the meantime instead of silently overwriting it.
	retryOpts.SetMatchETagExcept("*")
	_, retryErr := m.client.PutObject(retryCtx, m.bucketName, filePath, r, size, retryOpts)
	if retryErr == nil {
		return nil
	}

	// A conditional conflict (or another ambiguous failure) still gets a final
	// HEAD: a matching object is a recovered success, a differing one conflicts.
	info, statErr = m.statReconciled(ctx, filePath)
	if statErr == nil {
		if objectMatches(info, size, contentType) {
			return nil
		}
		return fmt.Errorf("%w: %s (size %d, content-type %q)", ErrObjectConflict, filePath, info.Size, info.ContentType)
	}
	if isObjectNotFound(statErr) {
		return fmt.Errorf("failed to store object after retry: %w (first attempt: %v)", retryErr, putErr)
	}
	return fmt.Errorf("failed to store object after retry: %w (first attempt: %v; HEAD reconciliation failed: %v)", retryErr, putErr, statErr)
}

// statReconciled uses a context detached from request cancellation: the whole
// point is to check whether an upload whose response timed out actually landed.
func (m *MinioMediaStorage) statReconciled(ctx context.Context, filePath string) (minio.ObjectInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	statCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reconcileTimeout)
	defer cancel()
	return m.client.StatObject(statCtx, m.bucketName, filePath, minio.StatObjectOptions{})
}

func (m *MinioMediaStorage) urlFor(ctx context.Context, filePath string) (string, error) {
	if m.publicURL != "" {
		return m.publicURL + "/" + filePath, nil
	}
	// Gerando URL assinada com validade de 7 dias
	reqParams := make(url.Values)
	presignedURL, err := m.client.PresignedGetObject(ctx, m.bucketName, filePath, time.Hour*24*7, reqParams)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}
	return presignedURL.String(), nil
}

// objectMatches decides whether an existing object at the target key is the
// upload we attempted to store. ContentType is compared only when both sides
// report one (some S3-compatible servers omit it on HEAD).
func objectMatches(info minio.ObjectInfo, size int64, contentType string) bool {
	if size >= 0 && info.Size != size {
		return false
	}
	if info.ContentType != "" && contentType != "" &&
		!strings.EqualFold(strings.TrimSpace(info.ContentType), strings.TrimSpace(contentType)) {
		return false
	}
	return true
}

func isObjectNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	var resp minio.ErrorResponse
	if errors.As(err, &resp) {
		if resp.StatusCode == http.StatusNotFound {
			return true
		}
		switch resp.Code {
		case minio.NoSuchKey, "NoSuchObject", "NotFound":
			return true
		}
	}
	var ptr *minio.ErrorResponse
	if errors.As(err, &ptr) && ptr != nil {
		if ptr.StatusCode == http.StatusNotFound {
			return true
		}
		switch ptr.Code {
		case minio.NoSuchKey, "NoSuchObject", "NotFound":
			return true
		}
	}
	return false
}

// isAmbiguousPutError reports whether a failed PUT might still have committed
// (timeout, network loss, 408/429/5xx). Explicit 4xx denials are definitive and
// are not retried.
func isAmbiguousPutError(err error) bool {
	if err == nil {
		return false
	}
	var resp minio.ErrorResponse
	if errors.As(err, &resp) {
		if resp.Code == minio.AccessDenied || resp.Code == minio.NoSuchBucket ||
			resp.Code == minio.InvalidArgument || resp.Code == minio.InvalidBucketName ||
			resp.Code == minio.InvalidAccessKeyID || resp.Code == minio.SignatureDoesNotMatch ||
			resp.Code == minio.PreconditionFailed {
			return false
		}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
			resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
			return false
		}
	}
	var ptr *minio.ErrorResponse
	if errors.As(err, &ptr) && ptr != nil {
		if ptr.Code == minio.AccessDenied || ptr.Code == minio.NoSuchBucket ||
			ptr.Code == minio.InvalidArgument || ptr.Code == minio.InvalidBucketName ||
			ptr.Code == minio.InvalidAccessKeyID || ptr.Code == minio.SignatureDoesNotMatch ||
			ptr.Code == minio.PreconditionFailed {
			return false
		}
		if ptr.StatusCode >= 400 && ptr.StatusCode < 500 &&
			ptr.StatusCode != http.StatusRequestTimeout && ptr.StatusCode != http.StatusTooManyRequests {
			return false
		}
	}
	return true
}

// DeleteURL removes the object a public/presigned URL points at. It accepts a
// URL with or without the bucket prefix and refuses anything outside the
// wamux-medias/ folder this store writes, so a malformed/foreign URL cannot
// delete another object.
func (m *MinioMediaStorage) DeleteURL(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("invalid media URL")
	}
	path := strings.TrimPrefix(u.Path, "/")
	idx := strings.Index(path, "wamux-medias/")
	if idx < 0 {
		return fmt.Errorf("refusing to delete an object outside wamux-medias: %q", u.Path)
	}
	return m.Delete(ctx, path[idx:])
}

func (m *MinioMediaStorage) Delete(ctx context.Context, fileName string) error {
	// Resolve the full path for the file
	filePath, err := m.resolveFilePath(ctx, fileName)
	if err != nil {
		return fmt.Errorf("failed to resolve file path: %w", err)
	}

	err = m.client.RemoveObject(ctx, m.bucketName, filePath, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete object: %w", err)
	}
	return nil
}

func (m *MinioMediaStorage) GetURL(ctx context.Context, fileName string) (string, error) {
	// Resolve the full path for the file
	filePath, err := m.resolveFilePath(ctx, fileName)
	if err != nil {
		return "", fmt.Errorf("failed to resolve file path: %w", err)
	}

	// Check if object exists
	_, err = m.client.StatObject(ctx, m.bucketName, filePath, minio.StatObjectOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to get object stats: %w", err)
	}

	if m.publicURL != "" {
		return m.publicURL + "/" + filePath, nil
	}

	// Gerando URL assinada com validade de 7 dias
	reqParams := make(url.Values)
	presignedURL, err := m.client.PresignedGetObject(ctx, m.bucketName, filePath, time.Hour*24*7, reqParams)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return presignedURL.String(), nil
}
