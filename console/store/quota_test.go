package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRepositoryQuotaReservationLifecycle(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if reservation, err := s.ReserveQuotaBlob(ctx, "unlimited/repo", "sha256:any", "unlimited", 1<<30); err != nil || reservation != nil {
		t.Fatalf("unlimited repository reservation=%+v,%v", reservation, err)
	}
	if err := s.SetRepositoryQuota(ctx, "limited/repo", 150, map[string]int64{"sha256:existing": 100}); err != nil {
		t.Fatal(err)
	}
	quota, err := s.GetRepositoryQuota(ctx, "limited/repo")
	if err != nil || quota.UsedBytes != 100 || quota.ReservedBytes != 0 || quota.LimitBytes != 150 {
		t.Fatalf("initial quota=%+v,%v", quota, err)
	}
	first, err := s.ReserveQuotaBlob(ctx, "limited/repo", "sha256:first", "upload-first", 40)
	if err != nil || first == nil {
		t.Fatalf("first reservation=%+v,%v", first, err)
	}
	quota, _ = s.GetRepositoryQuota(ctx, "limited/repo")
	if quota.ReservedBytes != 40 {
		t.Fatalf("reserved bytes=%d", quota.ReservedBytes)
	}
	_, err = s.ReserveQuotaBlob(ctx, "limited/repo", "sha256:second", "upload-second", 20)
	var exceeded *QuotaExceededError
	if !errors.As(err, &exceeded) || exceeded.CurrentBytes != 140 || exceeded.LimitBytes != 150 || exceeded.UploadBytes != 20 {
		t.Fatalf("quota exceeded error=%+v", err)
	}
	_, err = s.ReserveQuotaBlob(ctx, "limited/repo", "sha256:first", "upload-duplicate", 5)
	if err == nil || !strings.Contains(err.Error(), "current usage 140 bytes, limit 150 bytes") {
		t.Fatalf("duplicate reservation error=%v", err)
	}
	if err := s.FinalizeQuotaReservation(ctx, first); err != nil {
		t.Fatal(err)
	}
	quota, _ = s.GetRepositoryQuota(ctx, "limited/repo")
	if quota.UsedBytes != 140 || quota.ReservedBytes != 0 {
		t.Fatalf("finalized quota=%+v", quota)
	}
	if reservation, err := s.ReserveQuotaBlob(ctx, "limited/repo", "sha256:first", "already-present", 40); err != nil || reservation != nil {
		t.Fatalf("existing blob reservation=%+v,%v", reservation, err)
	}
	if err := s.RemoveRepositoryQuotaBlob(ctx, "limited/repo", "sha256:first"); err != nil {
		t.Fatal(err)
	}
	quota, _ = s.GetRepositoryQuota(ctx, "limited/repo")
	if quota.UsedBytes != 100 {
		t.Fatalf("usage after blob delete=%d", quota.UsedBytes)
	}
}

func TestRepositoryQuotaBaselineReplaceAndDelete(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/app", 1000, map[string]int64{"sha256:a": 100, "sha256:b": 200}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRepositoryQuota(ctx, "org/app", 250, map[string]int64{"sha256:b": 200}); err != nil {
		t.Fatal(err)
	}
	quota, err := s.GetRepositoryQuota(ctx, "org/app")
	if err != nil || quota.UsedBytes != 200 || quota.LimitBytes != 250 {
		t.Fatalf("replaced quota=%+v,%v", quota, err)
	}
	quotas, err := s.ListRepositoryQuotas(ctx)
	if err != nil || len(quotas) != 1 || quotas[0].Repository != "org/app" {
		t.Fatalf("quota list=%+v,%v", quotas, err)
	}
	if err := s.DeleteRepositoryQuota(ctx, "org/app"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetRepositoryQuota(ctx, "org/app"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted quota error=%v", err)
	}
}

func TestPostgresRepositoryQuotaSerializesConcurrentCommits(t *testing.T) {
	dsn := os.Getenv("KREMISTRY_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("KREMISTRY_TEST_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, Postgres, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	repository := fmt.Sprintf("quota/concurrent-%d", time.Now().UnixNano())
	if err := s.SetRepositoryQuota(ctx, repository, 100, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteRepositoryQuota(context.Background(), repository) })

	type result struct {
		reservation *QuotaReservation
		err         error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			<-start
			reservation, err := s.ReserveQuotaBlob(ctx, repository, fmt.Sprintf("sha256:%d", i), fmt.Sprintf("upload-%d", i), 60)
			results <- result{reservation: reservation, err: err}
		}(i)
	}
	close(start)
	var succeeded, denied int
	for i := 0; i < 2; i++ {
		result := <-results
		if result.err == nil {
			succeeded++
			if err := s.FinalizeQuotaReservation(ctx, result.reservation); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var exceeded *QuotaExceededError
		if !errors.As(result.err, &exceeded) || exceeded.CurrentBytes != 60 || exceeded.LimitBytes != 100 {
			t.Fatalf("unexpected concurrent error=%v", result.err)
		}
		denied++
	}
	if succeeded != 1 || denied != 1 {
		t.Fatalf("concurrent reservations succeeded=%d denied=%d", succeeded, denied)
	}
	quota, err := s.GetRepositoryQuota(ctx, repository)
	if err != nil || quota.UsedBytes != 60 || quota.ReservedBytes != 0 {
		t.Fatalf("concurrent quota=%+v,%v", quota, err)
	}
}

// TestFinalizeQuotaReservationForBlobAlreadyCounted covers the insert that
// skips a blob the repository gained after its reservation was taken (ON
// CONFLICT DO NOTHING, or INSERT IGNORE on MySQL). The blob must be counted
// once and the reservation released.
func TestFinalizeQuotaReservationForBlobAlreadyCounted(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.SetRepositoryQuota(ctx, "org/app", 1000, map[string]int64{"sha256:base": 100}); err != nil {
		t.Fatal(err)
	}
	reservation, err := s.ReserveQuotaBlob(ctx, "org/app", "sha256:layer", "upload-1", 40)
	if err != nil || reservation == nil {
		t.Fatalf("reserve=%v,%v", reservation, err)
	}
	now := time.Now().UTC()
	if _, err := s.exec(ctx, `INSERT INTO repository_quota_blob (repository, digest, size_bytes, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"org/app", "sha256:layer", 40, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, `UPDATE repository_quota SET used_bytes = used_bytes + 40 WHERE repository = ?`, "org/app"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizeQuotaReservation(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	quota, err := s.GetRepositoryQuota(ctx, "org/app")
	if err != nil || quota.UsedBytes != 140 || quota.ReservedBytes != 0 {
		t.Fatalf("quota=%+v,%v want used 140, reserved 0", quota, err)
	}
}
