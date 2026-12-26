package quota

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	distribution "github.com/distribution/distribution/v3"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/registry/api/errcode"
	registrystorage "github.com/distribution/distribution/v3/registry/storage"
	"github.com/distribution/reference"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func quotaTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type fakeBlobStore struct {
	distribution.BlobStore
	writer        *fakeBlobWriter
	createOptions distribution.CreateOptions
	putCalls      int
	deleteCalls   int
}

func (s *fakeBlobStore) Create(_ context.Context, options ...distribution.BlobCreateOption) (distribution.BlobWriter, error) {
	s.createOptions = distribution.CreateOptions{}
	for _, option := range options {
		if err := option.Apply(&s.createOptions); err != nil {
			return nil, err
		}
	}
	return s.writer, nil
}

func (s *fakeBlobStore) Put(_ context.Context, mediaType string, content []byte) (v1.Descriptor, error) {
	s.putCalls++
	return v1.Descriptor{Digest: digest.FromBytes(content), Size: int64(len(content)), MediaType: mediaType}, nil
}

func (s *fakeBlobStore) Delete(context.Context, digest.Digest) error {
	s.deleteCalls++
	return nil
}

type fakeBlobWriter struct {
	distribution.BlobWriter
	id          string
	size        int64
	commitCalls int
}

func (w *fakeBlobWriter) Write(p []byte) (int, error) { w.size += int64(len(p)); return len(p), nil }
func (w *fakeBlobWriter) ReadFrom(r io.Reader) (int64, error) {
	p, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	_, err = w.Write(p)
	return int64(len(p)), err
}
func (w *fakeBlobWriter) Close() error                 { return nil }
func (w *fakeBlobWriter) Size() int64                  { return w.size }
func (w *fakeBlobWriter) ID() string                   { return w.id }
func (w *fakeBlobWriter) StartedAt() time.Time         { return time.Now().UTC() }
func (w *fakeBlobWriter) Cancel(context.Context) error { return nil }
func (w *fakeBlobWriter) Commit(_ context.Context, provisional v1.Descriptor) (v1.Descriptor, error) {
	w.commitCalls++
	provisional.Size = w.size
	return provisional, nil
}

func TestBlobCommitDeniedBeforeStorageWhenQuotaExceeded(t *testing.T) {
	ctx := context.Background()
	s := quotaTestStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/app", 100, map[string]int64{"sha256:existing": 90}); err != nil {
		t.Fatal(err)
	}
	underlyingWriter := &fakeBlobWriter{id: "upload-denied", size: 20}
	underlyingStore := &fakeBlobStore{writer: underlyingWriter}
	writer := (&quotaBlobStore{BlobStore: underlyingStore, store: s, repository: "org/app"}).wrap(underlyingWriter)
	_, err := writer.Commit(ctx, v1.Descriptor{Digest: digest.FromString("denied")})
	var quotaError errcode.Error
	if err == nil || !strings.Contains(err.Error(), "current usage 90 bytes, limit 100 bytes") ||
		!strings.Contains(err.Error(), "upload 20 bytes") || !asErrorCode(err, &quotaError) || quotaError.Code != errcode.ErrorCodeDenied {
		t.Fatalf("commit error=%T %v", err, err)
	}
	if underlyingWriter.commitCalls != 0 {
		t.Fatalf("underlying commit called %d times", underlyingWriter.commitCalls)
	}
}

func asErrorCode(err error, target *errcode.Error) bool {
	value, ok := err.(errcode.Error)
	if ok {
		*target = value
	}
	return ok
}

func TestBlobCommitWithinQuotaAndUnlimitedRepository(t *testing.T) {
	ctx := context.Background()
	s := quotaTestStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/app", 100, map[string]int64{"sha256:existing": 60}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		repository string
		wantUsed   int64
	}{
		{repository: "org/app", wantUsed: 90},
		{repository: "org/unlimited"},
	} {
		writer := &fakeBlobWriter{id: "upload-" + tc.repository, size: 30}
		underlying := &fakeBlobStore{writer: writer}
		wrapped := (&quotaBlobStore{BlobStore: underlying, store: s, repository: tc.repository}).wrap(writer)
		if _, err := wrapped.Commit(ctx, v1.Descriptor{Digest: digest.FromString(tc.repository)}); err != nil {
			t.Fatalf("commit %s: %v", tc.repository, err)
		}
		if writer.commitCalls != 1 {
			t.Fatalf("underlying commit %s calls=%d", tc.repository, writer.commitCalls)
		}
		if tc.wantUsed > 0 {
			quota, err := s.GetRepositoryQuota(ctx, tc.repository)
			if err != nil || quota.UsedBytes != tc.wantUsed || quota.ReservedBytes != 0 {
				t.Fatalf("quota after commit=%+v,%v", quota, err)
			}
		}
	}
}

func TestQuotaDisablesCrossRepositoryMountOnlyWhenConfigured(t *testing.T) {
	ctx := context.Background()
	s := quotaTestStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/limited", 100, nil); err != nil {
		t.Fatal(err)
	}
	from, err := reference.WithName("org/source")
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := reference.WithDigest(from, digest.FromString("mount"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		repository string
		wantMount  bool
	}{
		{repository: "org/limited", wantMount: false},
		{repository: "org/unlimited", wantMount: true},
	} {
		underlying := &fakeBlobStore{writer: &fakeBlobWriter{id: "mount-" + tc.repository}}
		wrapped := &quotaBlobStore{BlobStore: underlying, store: s, repository: tc.repository}
		if _, err := wrapped.Create(ctx, registrystorage.WithMountFrom(canonical)); err != nil {
			t.Fatalf("create %s: %v", tc.repository, err)
		}
		if underlying.createOptions.Mount.ShouldMount != tc.wantMount {
			t.Fatalf("repository %s mount=%t want %t", tc.repository, underlying.createOptions.Mount.ShouldMount, tc.wantMount)
		}
	}
}

func TestMonolithicPutUsesQuotaReservation(t *testing.T) {
	ctx := context.Background()
	s := quotaTestStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/app", 4, nil); err != nil {
		t.Fatal(err)
	}
	underlying := &fakeBlobStore{}
	wrapped := &quotaBlobStore{BlobStore: underlying, store: s, repository: "org/app"}
	if _, err := wrapped.Put(ctx, "application/octet-stream", []byte("12345")); err == nil {
		t.Fatal("over-quota monolithic put succeeded")
	}
	if underlying.putCalls != 0 {
		t.Fatal("underlying put called before quota denial")
	}
}
