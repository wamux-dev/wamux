package minio_storage

import (
	"context"
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
)

type storedObject struct {
	data        []byte
	contentType string
}

type fakeS3Client struct {
	mu              sync.Mutex
	objects         map[string]storedObject
	putErrs         []error
	commitOnErr     map[int]bool
	puts            int
	conditionalPuts int
	statCalls       int
	presignCalls    int
	onConditional   func(*fakeS3Client)
	statHook        func(*fakeS3Client, string) (minio.ObjectInfo, error, bool)
}

func newFakeS3() *fakeS3Client {
	return &fakeS3Client{objects: map[string]storedObject{}, commitOnErr: map[int]bool{}}
}

func (f *fakeS3Client) seed(key string, data []byte, contentType string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[key] = storedObject{data: append([]byte(nil), data...), contentType: contentType}
}

func (f *fakeS3Client) snapshot(key string) (storedObject, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	obj, ok := f.objects[key]
	if ok {
		obj.data = append([]byte(nil), obj.data...)
	}
	return obj, ok
}

func (f *fakeS3Client) PutObject(_ context.Context, _, objectName string, reader io.Reader, _ int64, opts minio.PutObjectOptions) (minio.UploadInfo, error) {
	f.mu.Lock()
	idx := f.puts
	f.puts++
	conditional := opts.Header().Get("If-None-Match") == "*"
	if conditional {
		f.conditionalPuts++
		hook := f.onConditional
		if hook != nil {
			f.onConditional = nil
			f.mu.Unlock()
			hook(f)
			f.mu.Lock()
		}
	}
	data, readErr := io.ReadAll(reader)
	if readErr != nil {
		f.mu.Unlock()
		return minio.UploadInfo{}, readErr
	}
	if conditional {
		if _, exists := f.objects[objectName]; exists {
			f.mu.Unlock()
			return minio.UploadInfo{}, minio.ErrorResponse{
				StatusCode: 412, Code: minio.PreconditionFailed, BucketName: "media", Key: objectName,
			}
		}
	}
	var putErr error
	if idx < len(f.putErrs) {
		putErr = f.putErrs[idx]
	}
	if putErr != nil {
		if f.commitOnErr[idx] {
			f.objects[objectName] = storedObject{data: data, contentType: opts.ContentType}
		}
		f.mu.Unlock()
		return minio.UploadInfo{}, putErr
	}
	f.objects[objectName] = storedObject{data: data, contentType: opts.ContentType}
	f.mu.Unlock()
	return minio.UploadInfo{Key: objectName, Size: int64(len(data)), ETag: "etag"}, nil
}

func (f *fakeS3Client) StatObject(_ context.Context, _, objectName string, _ minio.StatObjectOptions) (minio.ObjectInfo, error) {
	f.mu.Lock()
	f.statCalls++
	if f.statHook != nil {
		if info, err, handled := f.statHook(f, objectName); handled {
			f.mu.Unlock()
			return info, err
		}
	}
	obj, ok := f.objects[objectName]
	f.mu.Unlock()
	if !ok {
		return minio.ObjectInfo{}, minio.ErrorResponse{StatusCode: 404, Code: minio.NoSuchKey, BucketName: "media", Key: objectName}
	}
	return minio.ObjectInfo{Key: objectName, Size: int64(len(obj.data)), ContentType: obj.contentType}, nil
}

func (f *fakeS3Client) PresignedGetObject(_ context.Context, _, objectName string, _ time.Duration, _ url.Values) (*url.URL, error) {
	f.mu.Lock()
	f.presignCalls++
	f.mu.Unlock()
	return url.Parse("https://s3.example.test/media/" + objectName + "?X-Amz-Signature=stub")
}

func (f *fakeS3Client) RemoveObject(_ context.Context, _, objectName string, _ minio.RemoveObjectOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, objectName)
	return nil
}

func testStore(fake *fakeS3Client) *MinioMediaStorage {
	return &MinioMediaStorage{client: fake, bucketName: "media", publicURL: "https://cdn.example.test"}
}

func TestStoreRecoversCommittedUploadAfterAmbiguousError(t *testing.T) {
	fake := newFakeS3()
	// The server committed the object but the response was lost.
	fake.putErrs = []error{context.DeadlineExceeded}
	fake.commitOnErr[0] = true
	store := testStore(fake)
	payload := []byte("important bytes")
	url, err := store.StoreReader(context.Background(), strings.NewReader(string(payload)), int64(len(payload)), "doc.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreReader: %v", err)
	}
	if fake.puts != 1 || fake.conditionalPuts != 0 {
		t.Fatalf("puts=%d conditional=%d, want one conditional-free put", fake.puts, fake.conditionalPuts)
	}
	if fake.statCalls != 1 {
		t.Fatalf("HEAD checks = %d, want 1", fake.statCalls)
	}
	obj, ok := fake.snapshot("wamux-medias/doc.bin")
	if !ok || string(obj.data) != string(payload) || obj.contentType != "application/octet-stream" {
		t.Fatalf("stored object = %+v (ok=%v)", obj, ok)
	}
	if url != "https://cdn.example.test/wamux-medias/doc.bin" {
		t.Fatalf("url = %q", url)
	}
}

func TestStoreRetriesConditionallyWhenAmbiguousAndAbsent(t *testing.T) {
	fake := newFakeS3()
	fake.putErrs = []error{context.DeadlineExceeded, nil}
	store := testStore(fake)
	store.publicURL = "" // exercise presigned URL generation after recovery
	payload := "payload that must be rewound and resent"
	reader := strings.NewReader(payload)
	url, err := store.StoreReader(context.Background(), reader, int64(len(payload)), "video.mp4", "video/mp4")
	if err != nil {
		t.Fatalf("StoreReader: %v", err)
	}
	if fake.puts != 2 || fake.conditionalPuts != 1 {
		t.Fatalf("puts=%d conditional=%d, want 2/1", fake.puts, fake.conditionalPuts)
	}
	obj, ok := fake.snapshot("wamux-medias/video.mp4")
	if !ok || string(obj.data) != payload || obj.contentType != "video/mp4" {
		t.Fatalf("stored object = %+v (ok=%v), payload may not have been rewound", obj, ok)
	}
	if !strings.Contains(url, "X-Amz-Signature") {
		t.Fatalf("url = %q, want presigned URL", url)
	}
}

func TestStoreDoesNotOverwriteConflictingObject(t *testing.T) {
	fake := newFakeS3()
	fake.seed("wamux-medias/doc.bin", []byte("pre-existing other content"), "application/pdf")
	fake.putErrs = []error{context.DeadlineExceeded}
	store := testStore(fake)
	payload := []byte("new payload")
	_, err := store.StoreReader(context.Background(), strings.NewReader(string(payload)), int64(len(payload)), "doc.bin", "application/pdf")
	if !errors.Is(err, ErrObjectConflict) {
		t.Fatalf("err = %v, want ErrObjectConflict", err)
	}
	if fake.puts != 1 || fake.conditionalPuts != 0 {
		t.Fatalf("puts=%d conditional=%d, want 1/0 (no overwrite retry)", fake.puts, fake.conditionalPuts)
	}
	obj, _ := fake.snapshot("wamux-medias/doc.bin")
	if string(obj.data) != "pre-existing other content" {
		t.Fatalf("existing object was overwritten: %q", obj.data)
	}
}

func TestStoreConflictsOnContentTypeMismatch(t *testing.T) {
	fake := newFakeS3()
	fake.seed("wamux-medias/doc.bin", []byte("same-size"), "text/plain")
	fake.putErrs = []error{context.DeadlineExceeded}
	store := testStore(fake)
	_, err := store.StoreReader(context.Background(), strings.NewReader("same-size"), int64(len("same-size")), "doc.bin", "application/pdf")
	if !errors.Is(err, ErrObjectConflict) {
		t.Fatalf("err = %v, want ErrObjectConflict", err)
	}
}

func TestStoreConditionalRaceWithMatchingObjectRecovers(t *testing.T) {
	fake := newFakeS3()
	payload := []byte("race payload")
	fake.putErrs = []error{context.DeadlineExceeded, minio.ErrorResponse{StatusCode: 412, Code: minio.PreconditionFailed}}
	fake.onConditional = func(f *fakeS3Client) {
		f.seed("wamux-medias/race.bin", payload, "application/octet-stream")
	}
	store := testStore(fake)
	_, err := store.StoreReader(context.Background(), strings.NewReader(string(payload)), int64(len(payload)), "race.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreReader: %v", err)
	}
	if fake.puts != 2 || fake.conditionalPuts != 1 {
		t.Fatalf("puts=%d conditional=%d, want 2/1", fake.puts, fake.conditionalPuts)
	}
	if fake.statCalls != 2 {
		t.Fatalf("HEAD checks = %d, want 2 (before and after conditional retry)", fake.statCalls)
	}
}

func TestStoreConditionalRaceWithConflictingObjectFails(t *testing.T) {
	fake := newFakeS3()
	payload := []byte("our payload")
	fake.putErrs = []error{context.DeadlineExceeded, minio.ErrorResponse{StatusCode: 412, Code: minio.PreconditionFailed}}
	fake.onConditional = func(f *fakeS3Client) {
		f.seed("wamux-medias/race.bin", []byte("someone else's larger payload"), "application/octet-stream")
	}
	store := testStore(fake)
	_, err := store.StoreReader(context.Background(), strings.NewReader(string(payload)), int64(len(payload)), "race.bin", "application/octet-stream")
	if !errors.Is(err, ErrObjectConflict) {
		t.Fatalf("err = %v, want ErrObjectConflict", err)
	}
	obj, _ := fake.snapshot("wamux-medias/race.bin")
	if string(obj.data) != "someone else's larger payload" {
		t.Fatalf("conflicting object was overwritten: %q", obj.data)
	}
}

func TestStoreDefinitiveErrorDoesNotRetry(t *testing.T) {
	fake := newFakeS3()
	fake.putErrs = []error{minio.ErrorResponse{StatusCode: 403, Code: minio.AccessDenied}}
	store := testStore(fake)
	_, err := store.StoreReader(context.Background(), strings.NewReader("data"), 4, "doc.bin", "application/octet-stream")
	if err == nil || !strings.Contains(err.Error(), "failed to store object") {
		t.Fatalf("err = %v, want store error", err)
	}
	if fake.puts != 1 || fake.conditionalPuts != 0 {
		t.Fatalf("puts=%d conditional=%d, want 1/0", fake.puts, fake.conditionalPuts)
	}
}

func TestStoreNonSeekableReaderRecoversOrFailsWithoutRetry(t *testing.T) {
	payload := "streamed once"
	fake := newFakeS3()
	fake.putErrs = []error{context.DeadlineExceeded}
	store := testStore(fake)
	nonSeekable := io.NopCloser(strings.NewReader(payload))
	_, err := store.StoreReader(context.Background(), nonSeekable, int64(len(payload)), "stream.bin", "application/octet-stream")
	if err == nil || !strings.Contains(err.Error(), "not seekable") {
		t.Fatalf("err = %v, want not-seekable failure", err)
	}
	if fake.puts != 1 || fake.conditionalPuts != 0 {
		t.Fatalf("puts=%d conditional=%d, want no blind retry", fake.puts, fake.conditionalPuts)
	}

	// The same non-seekable reader still recovers a committed upload via HEAD.
	fake2 := newFakeS3()
	fake2.putErrs = []error{context.DeadlineExceeded}
	fake2.commitOnErr[0] = true
	_, err = testStore(fake2).StoreReader(context.Background(), io.NopCloser(strings.NewReader(payload)), int64(len(payload)), "stream.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("recover committed non-seekable: %v", err)
	}
	if fake2.puts != 1 || fake2.statCalls != 1 {
		t.Fatalf("puts=%d stats=%d", fake2.puts, fake2.statCalls)
	}
}

func TestStoreReconcilesWithCanceledRequestContext(t *testing.T) {
	fake := newFakeS3()
	fake.putErrs = []error{context.Canceled}
	fake.commitOnErr[0] = true
	store := testStore(fake)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	payload := []byte("landed despite cancel")
	url, err := store.StoreReader(ctx, strings.NewReader(string(payload)), int64(len(payload)), "c.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreReader: %v", err)
	}
	if fake.puts != 1 || url == "" {
		t.Fatalf("puts=%d url=%q", fake.puts, url)
	}
}

func TestStoreRetriesAfterDeadlineExceededContext(t *testing.T) {
	fake := newFakeS3()
	fake.putErrs = []error{context.DeadlineExceeded, nil}
	store := testStore(fake)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	payload := "deadline payload"
	_, err := store.StoreReader(ctx, strings.NewReader(payload), int64(len(payload)), "d.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreReader: %v", err)
	}
	if fake.puts != 2 || fake.conditionalPuts != 1 {
		t.Fatalf("puts=%d conditional=%d, want 2/1", fake.puts, fake.conditionalPuts)
	}
	obj, _ := fake.snapshot("wamux-medias/d.bin")
	if string(obj.data) != payload {
		t.Fatalf("stored data = %q, want payload", obj.data)
	}
}
