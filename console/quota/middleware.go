// Package quota registers Kremistry's repository middleware for pre-commit
// repository quota enforcement.
package quota

import (
	"context"
	"errors"

	distribution "github.com/distribution/distribution/v3"
	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/registry/api/errcode"
	repositorymiddleware "github.com/distribution/distribution/v3/registry/middleware/repository"
	"github.com/google/uuid"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	MiddlewareName = "kremistry-quota"
	// LegacyMiddlewareName is what configs written before the project was
	// renamed may still list.
	LegacyMiddlewareName = "dotgan-quota"
)

func init() {
	for _, name := range []string{MiddlewareName, LegacyMiddlewareName} {
		if err := repositorymiddleware.Register(name, newRepositoryMiddleware); err != nil {
			panic(err)
		}
	}
}

func newRepositoryMiddleware(_ context.Context, repository distribution.Repository, _ map[string]any) (distribution.Repository, error) {
	s, err := store.Default()
	if err != nil {
		return nil, err
	}
	return &quotaRepository{Repository: repository, store: s}, nil
}

type quotaRepository struct {
	distribution.Repository
	store *store.Store
}

func (r *quotaRepository) Blobs(ctx context.Context) distribution.BlobStore {
	return &quotaBlobStore{
		BlobStore:  r.Repository.Blobs(ctx),
		store:      r.store,
		repository: r.Named().Name(),
	}
}

type quotaBlobStore struct {
	distribution.BlobStore
	store      *store.Store
	repository string
}

func (s *quotaBlobStore) Create(ctx context.Context, options ...distribution.BlobCreateOption) (distribution.BlobWriter, error) {
	_, err := s.store.GetRepositoryQuota(ctx, s.repository)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writer, err := s.BlobStore.Create(ctx, options...)
		return s.wrap(writer), err
	case err != nil:
		return nil, err
	}
	var parsed distribution.CreateOptions
	for _, option := range options {
		if err := option.Apply(&parsed); err != nil {
			return nil, err
		}
	}
	// A successful cross-repository mount links immediately and returns no
	// writer to wrap. Under quota, intentionally fall back to a regular upload
	// so the final blob commit always passes through the reservation check.
	if parsed.Mount.ShouldMount {
		options = nil
	}
	writer, err := s.BlobStore.Create(ctx, options...)
	return s.wrap(writer), err
}

func (s *quotaBlobStore) Resume(ctx context.Context, id string) (distribution.BlobWriter, error) {
	writer, err := s.BlobStore.Resume(ctx, id)
	return s.wrap(writer), err
}

func (s *quotaBlobStore) Put(ctx context.Context, mediaType string, content []byte) (v1.Descriptor, error) {
	dgst := digest.FromBytes(content)
	reservation, err := s.store.ReserveQuotaBlob(ctx, s.repository, dgst.String(), uuid.NewString(), int64(len(content)))
	if err != nil {
		return v1.Descriptor{}, denied(err)
	}
	descriptor, err := s.BlobStore.Put(ctx, mediaType, content)
	if err != nil {
		_ = s.store.ReleaseQuotaReservation(ctx, reservation)
		return v1.Descriptor{}, err
	}
	if err := s.store.FinalizeQuotaReservation(ctx, reservation); err != nil {
		_ = s.BlobStore.Delete(ctx, descriptor.Digest)
		_ = s.store.RemoveRepositoryQuotaBlob(ctx, s.repository, descriptor.Digest.String())
		_ = s.store.ReleaseQuotaReservation(ctx, reservation)
		return v1.Descriptor{}, errcode.ErrorCodeUnknown.WithMessage("repository quota accounting failed")
	}
	return descriptor, nil
}

func (s *quotaBlobStore) Delete(ctx context.Context, dgst digest.Digest) error {
	if err := s.BlobStore.Delete(ctx, dgst); err != nil {
		return err
	}
	return s.store.RemoveRepositoryQuotaBlob(ctx, s.repository, dgst.String())
}

func (s *quotaBlobStore) wrap(writer distribution.BlobWriter) distribution.BlobWriter {
	if writer == nil {
		return nil
	}
	return &quotaBlobWriter{BlobWriter: writer, blobStore: s.BlobStore, store: s.store, repository: s.repository}
}

type quotaBlobWriter struct {
	distribution.BlobWriter
	blobStore  distribution.BlobStore
	store      *store.Store
	repository string
}

func (w *quotaBlobWriter) Commit(ctx context.Context, provisional v1.Descriptor) (v1.Descriptor, error) {
	reservation, err := w.store.ReserveQuotaBlob(ctx, w.repository, provisional.Digest.String(), w.ID(), w.Size())
	if err != nil {
		return v1.Descriptor{}, denied(err)
	}
	canonical, err := w.BlobWriter.Commit(ctx, provisional)
	if err != nil {
		_ = w.store.ReleaseQuotaReservation(ctx, reservation)
		return v1.Descriptor{}, err
	}
	if err := w.store.FinalizeQuotaReservation(ctx, reservation); err != nil {
		_ = w.blobStore.Delete(ctx, canonical.Digest)
		_ = w.store.RemoveRepositoryQuotaBlob(ctx, w.repository, canonical.Digest.String())
		_ = w.store.ReleaseQuotaReservation(ctx, reservation)
		return v1.Descriptor{}, errcode.ErrorCodeUnknown.WithMessage("repository quota accounting failed")
	}
	return canonical, nil
}

func denied(err error) error {
	return errcode.ErrorCodeDenied.WithMessage(err.Error())
}
