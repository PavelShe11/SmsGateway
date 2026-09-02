package service

import (
	"context"

	"github.com/google/uuid"
)

// Вид сигнала — что инстанс-владелец сокета должен сделать с устройством.
const (
	SignalDispatch  = "dispatch"  // доставить зафиксированные, но не переданные SMS
	SignalConfig    = "config"    // переслать server:config + server:device_state
	SignalKick      = "kick"      // разорвать соединение
	SignalReconnect = "reconnect" // command:reconnect
)

// SignalPublisher — широковещательная публикация сигнала всем инстансам.
// Ошибку вызывающий логирует и идёт дальше: NOTIFY — fire-and-forget по построению
// (§7), и неудачная публикация ничем не отличается от потерянной по дороге.
type SignalPublisher interface {
	Publish(ctx context.Context, kind string, deviceID uuid.UUID) error
}
