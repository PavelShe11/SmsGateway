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
)

// smsLifecycleTree описывает жизненный цикл SMS как дерево (одно для любого
// направления): значение — прямые потомки (статусы, в которые можно перейти
// следующим шагом). Переход на любой более глубокий узел поддерева (не только
// на прямого потомка) также разрешён — это позволяет "перепрыгивать" через
// промежуточные статусы, если устройство или пользователь сообщают о более
// позднем статусе напрямую. Переходы назад или в сторону (не по дереву)
// запрещены.
//
// Поддеревья processing и sent продублированы в queries/sms.sql (UpdateSmsStatus,
// UpdateSmsDeviceTook — колонки processing_at и sent_at): меняя дерево, править и их.
var smsLifecycleTree = map[SmsStatus][]SmsStatus{
	SmsStatusPending:       {SmsStatusProcessing, SmsStatusCanceled},
	SmsStatusProcessing:    {SmsStatusSent, SmsStatusSendError},
	SmsStatusSent:          {SmsStatusDelivered, SmsStatusDeliveryError},
	SmsStatusSendError:     {},
	SmsStatusDelivered:     {},
	SmsStatusDeliveryError: {},
	SmsStatusCanceled:      {},
}

// NextStatuses возвращает статусы, в которые можно перейти непосредственно
// следующим шагом из текущего статуса.
func NextStatuses(from SmsStatus) []SmsStatus {
	next := smsLifecycleTree[from]
	result := make([]SmsStatus, len(next))
	copy(result, next)
	return result
}

// FutureStatuses возвращает все статусы, достижимые из текущего статуса в
// будущем (всё поддерево, не только прямых потомков).
func FutureStatuses(from SmsStatus) []SmsStatus {
	var result []SmsStatus
	for _, next := range smsLifecycleTree[from] {
		result = append(result, next)
		result = append(result, FutureStatuses(next)...)
	}
	return result
}

// CanTransition сообщает, допустим ли переход из from в to: to должен быть
// потомком from в дереве жизненного цикла (прямым или через несколько шагов).
// Переход в тот же статус, назад или в сторону не допускается.
func CanTransition(from, to SmsStatus) bool {
	for _, next := range smsLifecycleTree[from] {
		if next == to || CanTransition(next, to) {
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
func (s SmsStatus) GreaterThan(other SmsStatus) bool {
	return CanTransition(other, s)
}

// LessThan сообщает, что s может в будущем перейти в other, то есть other
// достижим из s по дереву жизненного цикла.
func (s SmsStatus) LessThan(other SmsStatus) bool {
	return CanTransition(s, other)
}
