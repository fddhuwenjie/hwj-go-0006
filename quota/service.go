package quota

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrAccountNotFound     = errors.New("account not found")
	ErrReservationNotFound = errors.New("reservation not found")
	ErrInsufficientQuota   = errors.New("insufficient quota")
	ErrDuplicateRequest    = errors.New("duplicate request")
)

type accountState struct{ limit, used, reserved int64 }

type Service struct {
	mu           sync.RWMutex
	accounts     map[string]accountState
	reservations map[string]Reservation
	keys         map[string]string
	audit        []AuditEntry
	nextID       int64
	nextAudit    int64
}

func NewService() *Service {
	return &Service{accounts: make(map[string]accountState), reservations: make(map[string]Reservation), keys: make(map[string]string)}
}

func (s *Service) SetLimit(accountID string, limit int64) (Account, error) {
	if accountID == "" || limit < 0 {
		return Account{}, errors.New("account id and non-negative limit are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.accounts[accountID]
	if state.used+state.reserved > limit {
		return Account{}, ErrInsufficientQuota
	}
	state.limit = limit
	s.accounts[accountID] = state
	s.recordLocked(accountID, "", "limit_set", time.Now().UTC())
	return accountView(accountID, state), nil
}

func (s *Service) Reserve(request ReserveRequest, now time.Time) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reserveLocked(request, now.UTC())
}

func (s *Service) ReserveBatch(requests []ReserveRequest, now time.Time) ([]Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	working := make(map[string]accountState, len(s.accounts))
	for id, state := range s.accounts {
		working[id] = state
	}
	seen := make(map[string]struct{}, len(requests))
	for _, request := range requests {
		state, ok := working[request.AccountID]
		if !ok {
			return nil, ErrAccountNotFound
		}
		if request.IdempotencyKey == "" || request.Amount <= 0 || request.TTL <= 0 {
			return nil, errors.New("invalid reservation")
		}
		key := request.AccountID + "\x00" + request.IdempotencyKey
		if _, ok := s.keys[key]; ok {
			return nil, ErrDuplicateRequest
		}
		if _, ok := seen[key]; ok {
			return nil, ErrDuplicateRequest
		}
		if state.limit-state.used-state.reserved < request.Amount {
			return nil, ErrInsufficientQuota
		}
		state.reserved += request.Amount
		working[request.AccountID] = state
		seen[key] = struct{}{}
	}
	result := make([]Reservation, 0, len(requests))
	for _, request := range requests {
		reservation, _ := s.reserveLocked(request, now.UTC())
		result = append(result, reservation)
	}
	return result, nil
}

func (s *Service) reserveLocked(request ReserveRequest, now time.Time) (Reservation, error) {
	state, ok := s.accounts[request.AccountID]
	if !ok {
		return Reservation{}, ErrAccountNotFound
	}
	if request.IdempotencyKey == "" || request.Amount <= 0 || request.TTL <= 0 {
		return Reservation{}, errors.New("invalid reservation")
	}
	key := request.AccountID + "\x00" + request.IdempotencyKey
	if id, ok := s.keys[key]; ok {
		return s.reservations[id], ErrDuplicateRequest
	}
	if state.limit-state.used-state.reserved < request.Amount {
		return Reservation{}, ErrInsufficientQuota
	}
	s.nextID++
	id := fmt.Sprintf("res_%06d", s.nextID)
	reservation := Reservation{ID: id, AccountID: request.AccountID, IdempotencyKey: request.IdempotencyKey, Amount: request.Amount, Status: "pending", CreatedAt: now, ExpiresAt: now.Add(request.TTL)}
	state.reserved += request.Amount
	s.accounts[request.AccountID] = state
	s.reservations[id] = reservation
	s.keys[key] = id
	s.recordLocked(request.AccountID, id, "reserved", now)
	return reservation, nil
}

func (s *Service) Commit(id string, now time.Time) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reservations[id]
	if !ok {
		return Reservation{}, ErrReservationNotFound
	}
	if r.Status == "committed" {
		return r, nil
	}
	if r.Status != "pending" {
		return r, errors.New("reservation is not pending")
	}
	if !now.Before(r.ExpiresAt) {
		s.expireLocked(&r, now.UTC())
		return r, errors.New("reservation expired")
	}
	state := s.accounts[r.AccountID]
	state.reserved -= r.Amount
	state.used += r.Amount
	s.accounts[r.AccountID] = state
	r.Status = "committed"
	s.reservations[id] = r
	s.recordLocked(r.AccountID, id, "committed", now.UTC())
	return r, nil
}

func (s *Service) Cancel(id string, now time.Time) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reservations[id]
	if !ok {
		return Reservation{}, ErrReservationNotFound
	}
	if r.Status == "cancelled" {
		return r, nil
	}
	if r.Status != "pending" {
		return r, errors.New("reservation is not pending")
	}
	state := s.accounts[r.AccountID]
	state.reserved -= r.Amount
	s.accounts[r.AccountID] = state
	r.Status = "cancelled"
	s.reservations[id] = r
	s.recordLocked(r.AccountID, id, "cancelled", now.UTC())
	return r, nil
}

func (s *Service) Expire(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, r := range s.reservations {
		if r.Status == "pending" && !now.Before(r.ExpiresAt) {
			s.expireLocked(&r, now.UTC())
			s.reservations[id] = r
			count++
		}
	}
	return count
}

func (s *Service) expireLocked(r *Reservation, now time.Time) {
	state := s.accounts[r.AccountID]
	state.reserved -= r.Amount
	s.accounts[r.AccountID] = state
	r.Status = "expired"
	s.reservations[r.ID] = *r
	s.recordLocked(r.AccountID, r.ID, "expired", now)
}

func (s *Service) Account(accountID string) (Account, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.accounts[accountID]
	if !ok {
		return Account{}, ErrAccountNotFound
	}
	return accountView(accountID, state), nil
}

func (s *Service) Audit(accountID, action string, limit int) []AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit < 1 {
		limit = 50
	}
	result := make([]AuditEntry, 0, limit)
	for i := len(s.audit) - 1; i >= 0; i-- {
		entry := s.audit[i]
		if (accountID == "" || entry.AccountID == accountID) && (action == "" || entry.Action == action) {
			result = append(result, entry)
			if len(result) == limit {
				break
			}
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Sequence > result[j].Sequence })
	return result
}

func (s *Service) recordLocked(accountID, reservationID, action string, at time.Time) {
	s.nextAudit++
	s.audit = append(s.audit, AuditEntry{Sequence: s.nextAudit, AccountID: accountID, ReservationID: reservationID, Action: action, At: at})
}
func accountView(id string, state accountState) Account {
	return Account{ID: id, Limit: state.limit, Used: state.used, Reserved: state.reserved, Available: state.limit - state.used - state.reserved}
}
