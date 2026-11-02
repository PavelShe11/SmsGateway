package repo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
)

type SmsRepo struct {
	q *sqlcdb.Queries
}

func NewSmsRepo(db sqlcdb.DBTX) *SmsRepo {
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
		RequestedDeviceID:        ptrToNullUUID(sms.RequestedDeviceID),
		RequestedSimID:           ptrToNullUUID(sms.RequestedSimID),
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		Error:                    nullStringToPtr(row.ErrorMessage),
		RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
		StatusAt:                 nullTimeToPtr(row.StatusAt),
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
		return nil, postgres.WrapUnavailable(err)
	}
	return smsFromRow(row), nil
}

// smsFromRow собирает SMS из строки формы FindSmsByID. Запросы записи статуса возвращают
// строку той же формы, поэтому их результат приводится к этому типу, а не маппится заново.
func smsFromRow(row sqlcdb.FindSmsByIDRow) *entity.Sms {
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		Error:                    nullStringToPtr(row.ErrorMessage),
		RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		DeviceTookName:           nullStringToPtr(row.DeviceTookName),
		RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		SimTookSlot:              nullInt32ToPtr(row.SimTookSlot),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
		StatusAt:                 nullTimeToPtr(row.StatusAt),
	}
}

// UpdateStatus возвращает SMS уже с новым статусом — в той же форме, что FindByID.
func (r *SmsRepo) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) (*entity.Sms, error) {
	row, err := r.q.UpdateSmsStatus(ctx, sqlcdb.UpdateSmsStatusParams{
		Status:       string(status),
		ErrorMessage: ptrToNullString(errMsg),
		ID:           id,
		UserID:       userID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrSmsNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return smsFromRow(sqlcdb.FindSmsByIDRow(row)), nil
}

func ptrToNullString(s *string) sql.NullString {
	if s != nil {
		return sql.NullString{String: *s, Valid: true}
	}
	return sql.NullString{}
}

func (r *SmsRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteSms(ctx, sqlcdb.DeleteSmsParams{
		ID:     id,
		UserID: userID,
	}))
}

func (r *SmsRepo) List(ctx context.Context, params service.ListSmsParams) ([]*entity.Sms, error) {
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
		return nil, postgres.WrapUnavailable(err)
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
			RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
			AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
			DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
			DeviceTookName:           nullStringToPtr(row.DeviceTookName),
			RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
			SimTookID:                nullUUIDToPtr(row.SimTookID),
			SimTookSlot:              nullInt32ToPtr(row.SimTookSlot),
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
			StatusAt:                 nullTimeToPtr(row.StatusAt),
		})
	}

	return result, nil
}

func (r *SmsRepo) CountByStatus(ctx context.Context, params service.ListSmsParams) (map[string]int64, error) {
	var dateFrom, dateTo time.Time
	if params.DateFrom != nil {
		dateFrom = *params.DateFrom
	}
	if params.DateTo != nil {
		dateTo = *params.DateTo
	}

	rows, err := r.q.CountSmsByStatus(ctx, sqlcdb.CountSmsByStatusParams{
		UserID:                   params.UserID,
		Search:                   params.Search,
		FilterDirection:          params.FilterDirection,
		FilterCorrespondentPhone: params.FilterCorrespondentPhone,
		FilterDevice:             params.FilterDevice,
		DateFrom:                 dateFrom,
		DateTo:                   dateTo,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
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
		DeviceID: deviceID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.ErrSmsNotFound
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return &entity.Sms{
		ID:                       row.ID,
		UserID:                   row.UserID,
		Message:                  row.Message,
		CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
		Direction:                entity.SmsDirection(row.Direction),
		Status:                   entity.SmsStatus(row.Status),
		RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
		AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
		DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
		RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
		SimTookID:                nullUUIDToPtr(row.SimTookID),
		ToSimSlot:                nullInt32ToPtr(row.SimSlot),
		CreatedAt:                row.CreatedAt,
		UpdatedAt:                row.UpdatedAt,
		StatusAt:                 nullTimeToPtr(row.StatusAt),
	}, nil
}

func (r *SmsRepo) ClaimForDevice(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error) {
	n, err := r.q.ClaimSmsForDevice(ctx, sqlcdb.ClaimSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		ID:               smsID,
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	return n == 1, nil
}

// UpdateDeviceTook возвращает обновлённую SMS. nil без ошибки — условие запроса не
// выполнено: SMS этому устройству не выдана, и запись ничего не изменила.
func (r *SmsRepo) UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string, statusAt *time.Time) (*entity.Sms, error) {
	row, err := r.q.UpdateSmsDeviceTook(ctx, sqlcdb.UpdateSmsDeviceTookParams{
		StatusAt:     ptrToNullTime(statusAt),
		DeviceTookID: uuid.NullUUID{UUID: deviceID, Valid: true},
		SimTookID:    ptrToNullUUID(simTookID),
		Status:       string(status),
		ErrorMessage: ptrToNullString(errMsg),
		ID:           smsID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return smsFromRow(sqlcdb.FindSmsByIDRow(row)), nil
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
		return nil, postgres.WrapUnavailable(err)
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
		StatusAt:                 nullTimeToPtr(row.StatusAt),
	}, nil
}

// MarkHanded — обёртка над MarkSmsHanded (§7): ставится ДО записи в сокет. Ноль строк
// означает, что пометку успел поставить кто-то другой — тогда и писать в сокет не наше
// дело (сам вызов sender'а решает hand в service).
func (r *SmsRepo) MarkHanded(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error) {
	n, err := r.q.MarkSmsHanded(ctx, sqlcdb.MarkSmsHandedParams{
		ID:               smsID,
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
	})
	if err != nil {
		return false, postgres.WrapUnavailable(err)
	}
	return n == 1, nil
}

// UnmarkHanded — обёртка над UnmarkSmsHanded: снимает пометку после неудачной записи
// в сокет, возвращая бронь в общий подбор без отмены самой выдачи (§7).
func (r *SmsRepo) UnmarkHanded(ctx context.Context, smsID, deviceID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.UnmarkSmsHanded(ctx, sqlcdb.UnmarkSmsHandedParams{
		ID:               smsID,
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
	}))
}

// FindHandedForDevice — задачи, уже отданные этому телефону, для переотправки при его
// реконнекте (§7, §16).
func (r *SmsRepo) FindHandedForDevice(ctx context.Context, deviceID uuid.UUID) ([]*entity.Sms, error) {
	return r.findForDevice(ctx, deviceID, true)
}

// FindClaimedUnhandedForDevice — зафиксированные за телефоном, но ещё не отданные ему
// задачи: то, что должен доставить инстанс-владелец, получив сигнал dispatch (§7).
func (r *SmsRepo) FindClaimedUnhandedForDevice(ctx context.Context, deviceID uuid.UUID) ([]*entity.Sms, error) {
	return r.findForDevice(ctx, deviceID, false)
}

func (r *SmsRepo) findForDevice(ctx context.Context, deviceID uuid.UUID, handed bool) ([]*entity.Sms, error) {
	rows, err := r.q.FindSmsForDevice(ctx, sqlcdb.FindSmsForDeviceParams{
		AssignedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		Handed:           handed,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	out := make([]*entity.Sms, 0, len(rows))
	for _, row := range rows {
		sms := &entity.Sms{
			ID:                       row.ID,
			UserID:                   row.UserID,
			Message:                  row.Message,
			CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
			Status:                   entity.SmsStatus(row.Status),
			RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
			RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
			AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
			ToSimSlot:                nullInt32ToPtr(row.RequestedSimSlot),
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
			StatusAt:                 nullTimeToPtr(row.StatusAt),
		}
		if row.HandedAt.Valid {
			sms.HandedAt = &row.HandedAt.Time
		}
		out = append(out, sms)
	}
	return out, nil
}

func (r *SmsRepo) DeviceHasAnySms(ctx context.Context, deviceID uuid.UUID) (bool, error) {
	v, err := r.q.DeviceHasAnySms(ctx, uuid.NullUUID{UUID: deviceID, Valid: true})
	return v, postgres.WrapUnavailable(err)
}

// ApplyUnbindStrategy применяет выбранную пользователем стратегию к ещё не отправленным
// (pending) SMS устройства при его отвязке. "hold" ничего не меняет здесь — обрабатывается
// query-time fallback-ом в FindPendingSmsForDevice.
func (r *SmsRepo) ApplyUnbindStrategy(ctx context.Context, deviceID, userID uuid.UUID, strategy string) error {
	switch strategy {
	case "cancel":
		return postgres.WrapUnavailable(r.q.CancelPendingSmsForDevice(ctx, sqlcdb.CancelPendingSmsForDeviceParams{
			RequestedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
			UserID:            userID,
		}))
	case "hold":
		return nil
	default: // "reassign" и любое неизвестное историческое значение
		return postgres.WrapUnavailable(r.q.ClearDeviceIDForPendingSms(ctx, sqlcdb.ClearDeviceIDForPendingSmsParams{
			RequestedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
			UserID:            userID,
		}))
	}
}

// CountIncomingForPeriod — входящие с since; нулевое since — за всё время.
func (r *SmsRepo) CountIncomingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error) {
	v, err := r.q.CountIncomingForPeriod(ctx, sqlcdb.CountIncomingForPeriodParams{UserID: userID, Since: since})
	return v, postgres.WrapUnavailable(err)
}

// CountOutgoingForPeriod — плитки исходящих с since; нулевое since — за всё время.
func (r *SmsRepo) CountOutgoingForPeriod(ctx context.Context, userID uuid.UUID, since time.Time) (service.OutgoingCounters, error) {
	row, err := r.q.CountOutgoingForPeriod(ctx, sqlcdb.CountOutgoingForPeriodParams{Since: since, UserID: userID})
	if err != nil {
		return service.OutgoingCounters{}, postgres.WrapUnavailable(err)
	}
	// Поля строки и service.OutgoingCounters совпадают по имени, типу и порядку — разойдутся, не скомпилируется.
	return service.OutgoingCounters(row), nil
}

// CreateIncomingBatch возвращает созданные записи: вебхукам (Task 6) нужно по одному
// событию sms:received на каждую, а не признак "что-то создалось".
func (r *SmsRepo) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []service.IncomingItem) ([]*entity.Sms, error) {
	messages := make([]string, len(items))
	phones := make([]string, len(items))
	simIDs := make([]string, len(items))
	statusAts := make([]string, len(items))

	for i, item := range items {
		if item.StatusAt != nil {
			statusAts[i] = item.StatusAt.Format(time.RFC3339Nano)
		}
		messages[i] = item.Message
		phones[i] = item.Phone
		if item.SimID != nil {
			simIDs[i] = item.SimID.String()
		}
	}

	rows, err := r.q.CreateIncomingSmsBatch(ctx, sqlcdb.CreateIncomingSmsBatchParams{
		UserID:       userID,
		Messages:     messages,
		PhoneNumbers: phones,
		DeviceTookID: deviceID,
		SimTookIds:   simIDs,
		StatusAts:    statusAts,
	})
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	created := make([]*entity.Sms, len(rows))
	for i, row := range rows {
		created[i] = &entity.Sms{
			ID:                       row.ID,
			UserID:                   row.UserID,
			Message:                  row.Message,
			CorrespondentPhoneNumber: row.CorrespondentPhoneNumber,
			Direction:                entity.SmsDirection(row.Direction),
			Status:                   entity.SmsStatus(row.Status),
			Error:                    nullStringToPtr(row.ErrorMessage),
			RequestedDeviceID:        nullUUIDToPtr(row.RequestedDeviceID),
			AssignedDeviceID:         nullUUIDToPtr(row.AssignedDeviceID),
			DeviceTookID:             nullUUIDToPtr(row.DeviceTookID),
			RequestedSimID:           nullUUIDToPtr(row.RequestedSimID),
			SimTookID:                nullUUIDToPtr(row.SimTookID),
			CreatedAt:                row.CreatedAt,
			UpdatedAt:                row.UpdatedAt,
			StatusAt:                 nullTimeToPtr(row.StatusAt),
		}
	}
	return created, nil
}

func (r *SmsRepo) SimHasAnySms(ctx context.Context, simID uuid.UUID) (bool, error) {
	v, err := r.q.SimHasAnySms(ctx, uuid.NullUUID{UUID: simID, Valid: true})
	return v, postgres.WrapUnavailable(err)
}

// ApplySimUnbindStrategy — зеркально ApplyUnbindStrategy, но для SMS, адресованных
// конкретной SIM (sms.sim_id), а не устройству напрямую.
func (r *SmsRepo) ApplySimUnbindStrategy(ctx context.Context, simID, userID uuid.UUID, strategy string) error {
	switch strategy {
	case "cancel":
		return postgres.WrapUnavailable(r.q.CancelPendingSmsForSim(ctx, sqlcdb.CancelPendingSmsForSimParams{
			RequestedSimID: uuid.NullUUID{UUID: simID, Valid: true},
			UserID:         userID,
		}))
	case "hold":
		return nil
	default: // "reassign" и любое неизвестное историческое значение
		return postgres.WrapUnavailable(r.q.ClearSimIDForPendingSms(ctx, sqlcdb.ClearSimIDForPendingSmsParams{
			RequestedSimID: uuid.NullUUID{UUID: simID, Valid: true},
			UserID:         userID,
		}))
	}
}

func (r *SmsRepo) FindStaleAnchorOwners(ctx context.Context, deviceID, excludeUserID uuid.UUID) ([]uuid.UUID, error) {
	v, err := r.q.FindPendingOwnersAnchoredToDevice(ctx, sqlcdb.FindPendingOwnersAnchoredToDeviceParams{
		RequestedDeviceID: uuid.NullUUID{UUID: deviceID, Valid: true},
		UserID:            excludeUserID,
	})
	return v, postgres.WrapUnavailable(err)
}

func (r *SmsRepo) FindStaleSimAnchorOwners(ctx context.Context, simID, excludeUserID uuid.UUID) ([]uuid.UUID, error) {
	v, err := r.q.FindPendingOwnersAnchoredToSim(ctx, sqlcdb.FindPendingOwnersAnchoredToSimParams{
		RequestedSimID: uuid.NullUUID{UUID: simID, Valid: true},
		UserID:         excludeUserID,
	})
	return v, postgres.WrapUnavailable(err)
}

func (r *SmsRepo) LockForWebhook(ctx context.Context, id, userID uuid.UUID) error {
	_, err := r.q.LockSmsForWebhook(ctx, sqlcdb.LockSmsForWebhookParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrSmsNotFound
	}
	return postgres.WrapUnavailable(err)
}

func ptrToNullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

func nullTimeToPtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
