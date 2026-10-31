package entity

// SmsStatus — статус SMS в рамках её жизненного цикла.
type SmsStatus string

const (
	SmsStatusPending       SmsStatus = "pending"
	SmsStatusProcessing    SmsStatus = "processing"
	SmsStatusSent          SmsStatus = "sent"
	SmsStatusSendError     SmsStatus = "send_error"
	SmsStatusDelivered     SmsStatus = "delivered"
	SmsStatusDeliveryError SmsStatus = "delivery_error"
	SmsStatusCanceled      SmsStatus = "canceled"
	SmsStatusReceived      SmsStatus = "received"
)

// outgoingSmsLifecycle описывает переходы статусов исходящих SMS: значение — прямые потомки
// (статусы, в которые можно перейти следующим шагом). Переход на любой более
// глубокий узел поддерева (не только на прямого потомка) также разрешён — это
// позволяет "перепрыгивать" через промежуточные статусы, если устройство или
// пользователь сообщают о более позднем статусе напрямую. Переходы назад или в сторону
// (не по дереву)
// запрещены.
//
// Поддеревья processing и sent продублированы в queries/sms.sql (UpdateSmsStatus,
// UpdateSmsDeviceTook — колонки processing_at и sent_at): меняя дерево, править и их.
// received — начальный терминальный статус только для входящих SMS; из pending
// он недостижим.
var outgoingSmsLifecycle = map[SmsStatus][]SmsStatus{
	SmsStatusPending:       {SmsStatusProcessing, SmsStatusCanceled},
	SmsStatusProcessing:    {SmsStatusSent, SmsStatusSendError},
	SmsStatusSent:          {SmsStatusDelivered, SmsStatusDeliveryError},
	SmsStatusSendError:     {},
	SmsStatusDelivered:     {},
	SmsStatusDeliveryError: {},
	SmsStatusCanceled:      {},
}

var incomingSmsLifecycle = map[SmsStatus][]SmsStatus{SmsStatusReceived: {}}

func smsLifecycle(direction SmsDirection) map[SmsStatus][]SmsStatus {
	switch direction {
	case SmsDirectionIncoming:
		return incomingSmsLifecycle
	case SmsDirectionOutgoing:
		return outgoingSmsLifecycle
	default:
		return nil
	}
}

// NextStatuses возвращает статусы, в которые можно перейти непосредственно
// следующим шагом из текущего статуса.
func NextStatuses(direction SmsDirection, from SmsStatus) []SmsStatus {
	next := smsLifecycle(direction)[from]
	result := make([]SmsStatus, len(next))
	copy(result, next)
	return result
}

// FutureStatuses возвращает все статусы, достижимые из текущего статуса в
// будущем (всё поддерево, не только прямых потомков).
func FutureStatuses(direction SmsDirection, from SmsStatus) []SmsStatus {
	var result []SmsStatus
	for _, next := range smsLifecycle(direction)[from] {
		result = append(result, next)
		result = append(result, FutureStatuses(direction, next)...)
	}
	return result
}

// CanTransition сообщает, допустим ли переход из from в to: to должен быть
// потомком from в дереве жизненного цикла (прямым или через несколько шагов).
// Переход в тот же статус, назад или в сторону не допускается.
func CanTransition(direction SmsDirection, from, to SmsStatus) bool {
	for _, next := range smsLifecycle(direction)[from] {
		if next == to || CanTransition(direction, next, to) {
			return true
		}
	}
	return false
}

// GreaterThan сообщает, что other был одним из предыдущих статусов на пути к
// s, то есть s достижим из other по дереву жизненного цикла. Статусы из
// разных ветвей дерева несравнимы: и GreaterThan, и LessThan для них дадут
// false (частичный, а не полный порядок — прямая линейность, как у Android
// Lifecycle.State, здесь недостижима из-за ветвления дерева).
func (s SmsStatus) GreaterThan(direction SmsDirection, other SmsStatus) bool {
	return CanTransition(direction, other, s)
}

// LessThan сообщает, что s может в будущем перейти в other, то есть other
// достижим из s по дереву жизненного цикла.
func (s SmsStatus) LessThan(direction SmsDirection, other SmsStatus) bool {
	return CanTransition(direction, s, other)
}
