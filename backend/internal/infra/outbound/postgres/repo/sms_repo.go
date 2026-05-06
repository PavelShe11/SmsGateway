package repo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type SmsRepo struct {
	q *sqlcdb.Queries
}

func NewSmsRepo(db *sqlx.DB) *SmsRepo {
	return &SmsRepo{q: sqlcdb.New(db)}
}

func nullUUIDToPtr(n uuid.NullUUID) *uuid.UUID {
	if n.Valid {
		v := n.UUID
		return &v
	}
	return nil
}

func ptrToNullUUID(p *uuid.UUID) uuid.NullUUID {
	if p != nil {
		return uuid.NullUUID{UUID: *p, Valid: true}
	}
	return uuid.NullUUID{}
}

func nullInt32ToPtr(n sql.NullInt32) *int32 {
	if n.Valid {
		v := n.Int32
		return &v
	}
	return nil
}

func nullStringToPtr(n sql.NullString) *string {
	if n.Valid {
		v := n.String
		return &v
	}
	return nil
}

func mapSmToEntity(row sqlcdb.Sm) *entity.Sms {
	return &entity.Sms{
		ID:           row.ID,
		UserID:       row.UserID,
		Message:      row.Message,
		PhoneNumber:  row.PhoneNumber,
		Direction:    entity.SmsDirection(row.Direction),
		Status:       entity.SmsStatus(row.Status),
		DeviceID:     nullUUIDToPtr(row.DeviceID),
		DeviceTookID: nullUUIDToPtr(row.DeviceTookID),
		ToSim:        nullInt32ToPtr(row.ToSim),
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}

func mapFindRowToEntity(row sqlcdb.FindSmsByIDRow) *entity.Sms {
	return &entity.Sms{
		ID:             row.ID,
		UserID:         row.UserID,
		Message:        row.Message,
		PhoneNumber:    row.PhoneNumber,
		Direction:      entity.SmsDirection(row.Direction),
		Status:         entity.SmsStatus(row.Status),
		DeviceID:       nullUUIDToPtr(row.DeviceID),
		DeviceTookID:   nullUUIDToPtr(row.DeviceTookID),
		DeviceTookName: nullStringToPtr(row.DeviceTookName),
		ToSim:          nullInt32ToPtr(row.ToSim),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func mapListRowToEntity(row sqlcdb.ListSmsRow) *entity.Sms {
	return &entity.Sms{
		ID:             row.ID,
		UserID:         row.UserID,
		Message:        row.Message,
		PhoneNumber:    row.PhoneNumber,
		Direction:      entity.SmsDirection(row.Direction),
		Status:         entity.SmsStatus(row.Status),
		DeviceID:       nullUUIDToPtr(row.DeviceID),
		DeviceTookID:   nullUUIDToPtr(row.DeviceTookID),
		DeviceTookName: nullStringToPtr(row.DeviceTookName),
		ToSim:          nullInt32ToPtr(row.ToSim),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func (r *SmsRepo) Create(ctx context.Context, sms *entity.Sms) (*entity.Sms, error) {
	row, err := r.q.CreateSms(ctx, sqlcdb.CreateSmsParams{
		UserID:      sms.UserID,
		Message:     sms.Message,
		PhoneNumber: sms.PhoneNumber,
		Direction:   sqlcdb.SmsDirection(sms.Direction),
		Status:      sqlcdb.SmsStatus(sms.Status),
		DeviceID:    ptrToNullUUID(sms.DeviceID),
		ToSim: sql.NullInt32{
			Int32: func() int32 {
				if sms.ToSim != nil {
					return *sms.ToSim
				}
				return 0
			}(),
			Valid: sms.ToSim != nil,
		},
	})
	if err != nil {
		return nil, err
	}
	return mapSmToEntity(row), nil
}

func (r *SmsRepo) FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	row, err := r.q.FindSmsByID(ctx, sqlcdb.FindSmsByIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrSmsNotFound
		}
		return nil, err
	}
	return mapFindRowToEntity(row), nil
}

func (r *SmsRepo) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus) error {
	return r.q.UpdateSmsStatus(ctx, sqlcdb.UpdateSmsStatusParams{
		ID:     id,
		UserID: userID,
		Status: sqlcdb.SmsStatus(status),
	})
}

func (r *SmsRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return r.q.DeleteSms(ctx, sqlcdb.DeleteSmsParams{
		ID:     id,
		UserID: userID,
	})
}

func (r *SmsRepo) List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, int64, error) {
	var dateFrom, dateTo time.Time
	if params.DateFrom != nil {
		dateFrom = *params.DateFrom
	}
	if params.DateTo != nil {
		dateTo = *params.DateTo
	}

	filterStatus := strings.Join(params.FilterStatus, ",")
	pageOffset := (params.Page - 1) * params.PageSize

	sqlcParams := sqlcdb.ListSmsParams{
		UserID:       params.UserID,
		Search:       params.Search,
		FilterStatus: filterStatus,
		FilterPhone:  params.FilterPhone,
		FilterDevice: params.FilterDevice,
		DateFrom:     dateFrom,
		DateTo:       dateTo,
		SortDesc:     params.SortDesc,
		PageOffset:   pageOffset,
		PageSize:     params.PageSize,
	}

	rows, err := r.q.ListSms(ctx, sqlcParams)
	if err != nil {
		return nil, 0, err
	}

	count, err := r.q.CountSms(ctx, sqlcdb.CountSmsParams{
		UserID:       params.UserID,
		Search:       params.Search,
		FilterStatus: filterStatus,
		FilterPhone:  params.FilterPhone,
		FilterDevice: params.FilterDevice,
		DateFrom:     dateFrom,
		DateTo:       dateTo,
	})
	if err != nil {
		return nil, 0, err
	}

	result := make([]*entity.Sms, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapListRowToEntity(row))
	}

	return result, count, nil
}

func (r *SmsRepo) CountByStatus(ctx context.Context, userID uuid.UUID) (map[string]int64, error) {
	rows, err := r.q.CountSmsByStatus(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make(map[string]int64, len(rows))
	for _, row := range rows {
		result[row.Status] = row.Count
	}

	return result, nil
}

func (r *SmsRepo) FindPendingForDevice(ctx context.Context, userID, deviceID uuid.UUID) (*entity.Sms, error) {
	row, err := r.q.FindPendingSmsForDevice(ctx, sqlcdb.FindPendingSmsForDeviceParams{
		UserID:   userID,
		DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrSmsNotFound
		}
		return nil, err
	}
	return mapSmToEntity(row), nil
}

func (r *SmsRepo) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, status entity.SmsStatus) error {
	return r.q.UpdateSmsDeviceTook(ctx, sqlcdb.UpdateSmsDeviceTookParams{
		ID:           smsID,
		DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Status:       sqlcdb.SmsStatus(status),
	})
}

func (r *SmsRepo) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, phone, message string) (*entity.Sms, error) {
	row, err := r.q.CreateSms(ctx, sqlcdb.CreateSmsParams{
		UserID:      userID,
		Message:     message,
		PhoneNumber: phone,
		Direction:   sqlcdb.SmsDirectionIncoming,
		Status:      sqlcdb.SmsStatusPending,
	})
	if err != nil {
		return nil, err
	}
	// Записываем device_took_id отдельным запросом, так как CREATE не включает это поле
	if err := r.q.UpdateSmsDeviceTook(ctx, sqlcdb.UpdateSmsDeviceTookParams{
		ID:           row.ID,
		DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Status:       sqlcdb.SmsStatusPending,
	}); err != nil {
		return nil, err
	}
	result := mapSmToEntity(row)
	result.DeviceTookID = &deviceID
	return result, nil
}
