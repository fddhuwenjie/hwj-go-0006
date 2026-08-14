package quota

import "time"

type Account struct {
	ID        string `json:"id"`
	Limit     int64  `json:"limit"`
	Used      int64  `json:"used"`
	Reserved  int64  `json:"reserved"`
	Available int64  `json:"available"`
}

type Reservation struct {
	ID             string    `json:"id"`
	AccountID      string    `json:"account_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Amount         int64     `json:"amount"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type ReserveRequest struct {
	AccountID      string
	IdempotencyKey string
	Amount         int64
	TTL            time.Duration
}

type AuditEntry struct {
	Sequence      int64     `json:"sequence"`
	AccountID     string    `json:"account_id"`
	ReservationID string    `json:"reservation_id"`
	Action        string    `json:"action"`
	At            time.Time `json:"at"`
}
