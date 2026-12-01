package domain

import "time"

// Issuance - факт выдачи вещи по одобренному обращению. Одна находка и одно обращение
// могут попасть в выдачу только один раз: это ограничения схемы, на них опирается D-03.
type Issuance struct {
	ID       int64
	ItemID   int64
	ClaimID  int64
	IssuedBy int64
	IssuedAt time.Time
}
