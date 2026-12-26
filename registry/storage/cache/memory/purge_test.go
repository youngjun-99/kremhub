package memory

import (
	"context"
	"errors"
	"testing"

	"github.com/distribution/distribution/v3"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func TestPurgeForgetsEveryDescriptor(t *testing.T) {
	ctx := context.Background()
	provider := NewInMemoryBlobDescriptorCacheProvider(10)
	repository, err := provider.RepositoryScoped("release/service")
	if err != nil {
		t.Fatal(err)
	}
	dgst := digest.FromString("layer")
	desc := v1.Descriptor{Digest: dgst, Size: 5, MediaType: "application/octet-stream"}
	if err := repository.SetDescriptor(ctx, dgst, desc); err != nil {
		t.Fatal(err)
	}
	provider.(interface{ Purge() }).Purge()
	for name, service := range map[string]distribution.BlobDescriptorService{"global": provider, "repository": repository} {
		if _, err := service.Stat(ctx, dgst); !errors.Is(err, distribution.ErrBlobUnknown) {
			t.Errorf("%s cache still answers: %v", name, err)
		}
	}
}
