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

func (r *SmsRepo) Create(ctx context.Context, sms *entity.Sms) (*entity.Sms, error) {
	row, err := r.q.CreateSms(ctx, sqlcdb.CreateSmsParams{
		UserID:                   sms.UserID,
		Message:                  sms.Message,
		CorrespondentPhoneNumber: sms.CorrespondentPhoneNumber,
		Direction:                sqlcdb.SmsDirection(sms.Direction),
		Status:                   string(sms.Status),
		DeviceID:                 ptrToNullUUID(sms.DeviceID),
		SimID:                    ptrToNullUUID(sms.SimID),
	})
	if err != nil {
		return nil, err
	}
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		Error:                    nullStringToPtr(row.ErrorMessage),
		DeviceID:                 nullUUIDToPtr(row.DeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		SimID:                    nullUUIDToPtr(row.SimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
	}, nil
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
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		Error:                    nullStringToPtr(row.ErrorMessage),
		DeviceID:                 nullUUIDToPtr(row.DeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		DeviceTookName:           nullStringToPtr(row.DeviceTookName),
		SimID:                    nullUUIDToPtr(row.SimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		SimTookSlot:              nullInt32ToPtr(row.SimTookSlot),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
	}, nil
}

func (r *SmsRepo) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	return r.q.UpdateSmsStatus(ctx, sqlcdb.UpdateSmsStatusParams{
		Status:       string(status),
		ErrorMessage: ptrToNullString(errMsg),
		ID:           id,
		UserID:       userID,
	})
}

func ptrToNullString(s *string) sql.NullString {
	if s != nil {
		return sql.NullString{String: *s, Valid: true}
	}
	return sql.NullString{}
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

	rows, err := r.q.ListSms(ctx, sqlcdb.ListSmsParams{
		UserID:                   params.UserID,
		Search:                   params.Search,
		FilterStatus:             filterStatus,
		FilterDirection:          params.FilterDirection,
		FilterCorrespondentPhone: params.FilterCorrespondentPhone,
		FilterDevice:             params.FilterDevice,
		DateFrom:                 dateFrom,
		DateTo:                   dateTo,
		SortDesc:                 params.SortDesc,
		PageOffset:               pageOffset,
		PageSize:                 params.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}

	count, err := r.q.CountSms(ctx, sqlcdb.CountSmsParams{
		UserID:                   params.UserID,
		Search:                   params.Search,
		FilterStatus:             filterStatus,
		FilterDirection:          params.FilterDirection,
		FilterCorrespondentPhone: params.FilterCorrespondentPhone,
		FilterDevice:             params.FilterDevice,
		DateFrom:                 dateFrom,
		DateTo:                   dateTo,
	})
	if err != nil {
		return nil, 0, err
	}

	result := make([]*entity.Sms, 0, len(rows))
	for _, row := range rows {
		result = append(result, &entity.Sms{
			ID:                       row.ID,
			UserID:                   row.UserID,
			Message:                  row.Message,
			CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
			Direction:                entity.SmsDirection(row.Direction),
			Status:                   entity.SmsStatus(row.Status),
			Error:                    nullStringToPtr(row.ErrorMessage),
			DeviceID:                 nullUUIDToPtr(row.DeviceID),
			AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
			DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
			DeviceTookName:           nullStringToPtr(row.DeviceTookName),
			SimID:                    nullUUIDToPtr(row.SimID),
			SimTookID:                nullUUIDToPtr(row.SimTookID),
			SimTookSlot:              nullInt32ToPtr(row.SimTookSlot),
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
		})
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
		UserID: userID,
		ID:     deviceID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrSmsNotFound
		}
		return nil, err
	}
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		DeviceID:                 nullUUIDToPtr(row.DeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		SimID:                    nullUUIDToPtr(row.SimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		ToSimSlot:                nullInt32ToPtr(row.SimSlot),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
	}, nil
}

func (r *SmsRepo) ClaimForDevice(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error) {
	n, err := r.q.ClaimSmsForDevice(ctx, sqlcdb.ClaimSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		ID:               smsID,
	})
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (r *SmsRepo) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	return r.q.UpdateSmsDeviceTook(ctx, sqlcdb.UpdateSmsDeviceTookParams{
		DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
		SimTookID:    ptrToNullUUID(simTookID),
		Status:       string(status),
		ErrorMessage: ptrToNullString(errMsg),
		ID:           smsID,
	})
}

func (r *SmsRepo) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error) {
	row, err := r.q.CreateIncomingSms(ctx, sqlcdb.CreateIncomingSmsParams{
		UserID:                   userID,
		Message:                  message,
		CorrespondentPhoneNumber: phone,
		DeviceTookID:             uuid.NullUUID{UUID: deviceID, Valid: true},
		SimTookID:                ptrToNullUUID(simID),
	})
	if err != nil {
		return nil, err
	}
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		DeviceTookID:             &deviceID,
		SimTookID:                simID,
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
	}, nil
}

func (r *SmsRepo) DeviceHasAnySms(ctx context.Context, deviceID uuid.UUID) (bool, error) {
	return r.q.DeviceHasAnySms(ctx, uuid.NullUUID{UUID: deviceID, Valid: true})
}

// ApplyUnbindStrategy применяет выбранную пользователем стратегию к ещё не отправленным
// (pending) SMS устройства при его отвязке. "hold" ничего не меняет здесь — обрабатывается
// query-time fallback-ом в FindPendingSmsForDevice.
func (r *SmsRepo) ApplyUnbindStrategy(ctx context.Context, deviceID, userID uuid.UUID, strategy string) error {
	switch strategy {
	case "cancel":
		return r.q.CancelPendingSmsForDevice(ctx, sqlcdb.CancelPendingSmsForDeviceParams{
			DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
			UserID:   userID,
		})
	case "hold":
		return nil
	default: // "reassign" и любое неизвестное историческое значение
		return r.q.ClearDeviceIDForPendingSms(ctx, sqlcdb.ClearDeviceIDForPendingSmsParams{
			DeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
			UserID:   userID,
		})
	}
}

func (r *SmsRepo) CountByStatusForPeriod(ctx context.Context, userID uuid.UUID, from *time.Time) (map[entity.SmsStatus]int64, error) {
	var fromTime time.Time
	if from != nil {
		fromTime = *from
	}
	rows, err := r.q.CountSmsByStatusForPeriod(ctx, sqlcdb.CountSmsByStatusForPeriodParams{
		UserID:  userID,
		Column2: fromTime,
	})
	if err != nil {
		return nil, err
	}
	result := make(map[entity.SmsStatus]int64, len(rows))
	for _, row := range rows {
		result[entity.SmsStatus(row.Status)] = row.Count
	}
	return result, nil
}

func (r *SmsRepo) CountIncomingForPeriod(ctx context.Context, userID uuid.UUID, from *time.Time) (int64, error) {
	var fromTime time.Time
	if from != nil {
		fromTime = *from
	}
	return r.q.CountIncomingForPeriod(ctx, sqlcdb.CountIncomingForPeriodParams{
		UserID:  userID,
		Column2: fromTime,
	})
}

func (r *SmsRepo) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []service.IncomingItem) error {
	messages := make([]string, len(items))
	phones := make([]string, len(items))
	simIDs := make([]string, len(items))

	for i, item := range items {
		messages[i] = item.Message
		phones[i] = item.Phone
		if item.SimID != nil {
			simIDs[i] = item.SimID.String()
		}
	}

	return r.q.CreateIncomingSmsBatch(ctx, sqlcdb.CreateIncomingSmsBatchParams{
		UserID:       userID,
		Messages:     messages,
		PhoneNumbers: phones,
		DeviceTookID: deviceID,
		SimTookIds:   simIDs,
	})
}

func (r *SmsRepo) SimHasAnySms(ctx context.Context, simID uuid.UUID) (bool, error) {
	return r.q.SimHasAnySms(ctx, uuid.NullUUID{UUID: simID, Valid: true})
}

// ApplySimUnbindStrategy — зеркально ApplyUnbindStrategy, но для SMS, адресованных
// конкретной SIM (sms.sim_id), а не устройству напрямую.
func (r *SmsRepo) ApplySimUnbindStrategy(ctx context.Context, simID, userID uuid.UUID, strategy string) error {
	switch strategy {
	case "cancel":
		return r.q.CancelPendingSmsForSim(ctx, sqlcdb.CancelPendingSmsForSimParams{
			SimID:  uuid.NullUUID{UUID: simID, Valid: true},
			UserID: userID,
		})
	case "hold":
		return nil
	default: // "reassign" и любое неизвестное историческое значение
		return r.q.ClearSimIDForPendingSms(ctx, sqlcdb.ClearSimIDForPendingSmsParams{
			SimID:  uuid.NullUUID{UUID: simID, Valid: true},
			UserID: userID,
		})
	}
}
