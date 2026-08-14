package quota

import (
	"errors"
	"testing"
	"time"
)

func TestReservationLifecycle(t *testing.T) {
	s := NewService()
	if _, err := s.SetLimit("team", 10); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	r, err := s.Reserve(ReserveRequest{AccountID: "team", IdempotencyKey: "job-1", Amount: 4, TTL: time.Minute}, now)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.Account("team")
	if a.Available != 6 || a.Reserved != 4 {
		t.Fatalf("account=%+v", a)
	}
	if _, err := s.Commit(r.ID, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	a, _ = s.Account("team")
	if a.Used != 4 || a.Reserved != 0 {
		t.Fatalf("account=%+v", a)
	}
	dup, err := s.Reserve(ReserveRequest{AccountID: "team", IdempotencyKey: "job-1", Amount: 4, TTL: time.Minute}, now)
	if !errors.Is(err, ErrDuplicateRequest) || dup.ID != r.ID {
		t.Fatalf("duplicate=%+v err=%v", dup, err)
	}
}

func TestBatchIsAtomicAndExpiryBoundary(t *testing.T) {
	s := NewService()
	_, _ = s.SetLimit("a", 5)
	_, _ = s.SetLimit("b", 2)
	now := time.Unix(200, 0)
	_, err := s.ReserveBatch([]ReserveRequest{{AccountID: "a", IdempotencyKey: "1", Amount: 3, TTL: time.Second}, {AccountID: "b", IdempotencyKey: "2", Amount: 3, TTL: time.Second}}, now)
	if !errors.Is(err, ErrInsufficientQuota) {
		t.Fatalf("err=%v", err)
	}
	a, _ := s.Account("a")
	if a.Reserved != 0 {
		t.Fatalf("partial batch=%+v", a)
	}
	r, err := s.Reserve(ReserveRequest{AccountID: "a", IdempotencyKey: "3", Amount: 5, TTL: time.Second}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Commit(r.ID, r.ExpiresAt); err == nil {
		t.Fatal("commit at expiry must fail")
	}
	a, _ = s.Account("a")
	if a.Available != 5 {
		t.Fatalf("expired account=%+v", a)
	}
}
