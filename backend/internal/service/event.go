package service

import (
	"context"

	"github.com/google/uuid"
)

// Вид события — что именно у пользователя изменилось. Гранулярность ровно та,
// с которой панель перечитывает данные: отдельного вида на каждое поле нет,
// потому что получатель всё равно перезапрашивает целиком.
const (
	EventSms    = "sms"    // изменился состав или статусы SMS
	EventDevice = "device" // изменилось устройство: онлайн, настройки, привязка
)

// UserEventPublisher — широковещательная публикация уведомления всем инстансам.
// Ошибку вызывающий логирует и идёт дальше: как и SignalPublisher, это
// fire-and-forget — неудачная публикация ничем не отличается от потерянной по
// дороге, а операция, которая её породила, уже состоялась и откату не подлежит.
type UserEventPublisher interface {
	Publish(ctx context.Context, kind string, userID uuid.UUID) error
	// PublishWithData — то же самое, но с полезной нагрузкой в кадре. Отдельный
	// метод, а не опциональный параметр у Publish: подавляющее большинство видов
	// событий (sms, device) данных не несёт и намеренно не должно.
	PublishWithData(ctx context.Context, kind string, userID uuid.UUID, data string) error
}
