package entity

import "github.com/google/uuid"

// DispatchTask — взятая в работу задача на проход распределения по аккаунту.
// Attempts — номер текущей попытки, считая с единицы.
type DispatchTask struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Attempts int32
	// TraceParent — трейс триггера в формате W3C; пусто, если трассировки не было.
	TraceParent string
}
