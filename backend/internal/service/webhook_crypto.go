package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
)

// Токен верификации и секрет подписи не хранятся: оба выводятся из серверного
// ключа по паре (user_id, url). Пара уникальна на уровне схемы, поэтому вывод
// однозначен, а пересоздание вебхука на тот же URL возвращает те же значения и
// не заставляет пользователя править конфиг своего сервера.
//
// Пространства имён обязаны различаться: токен пользователь по построению
// выкладывает в открытый доступ по своему URL, и выводись секрет той же
// формулой — публикация токена раскрывала бы подпись.
const (
	webhookVerifyNamespace = "verify"
	webhookSignNamespace   = "sign"
)

func deriveWebhookValue(signingKey []byte, namespace string, userID uuid.UUID, url string) string {
	mac := hmac.New(sha256.New, signingKey)
	mac.Write([]byte(namespace))
	mac.Write([]byte{'|'})
	mac.Write([]byte(userID.String()))
	mac.Write([]byte{'|'})
	mac.Write([]byte(url))
	return hex.EncodeToString(mac.Sum(nil))
}

// WebhookVerificationToken — значение, которое пользователь размещает на своём
// сервере, чтобы доказать владение URL.
func WebhookVerificationToken(signingKey []byte, userID uuid.UUID, url string) string {
	return deriveWebhookValue(signingKey, webhookVerifyNamespace, userID, url)
}

// WebhookSigningSecret — ключ, которым приёмник проверяет подпись каждой доставки.
// Префикс whsec_ не несёт смысла для проверки, он нужен человеку: секрет и токен
// лежат в модалке рядом, и перепутать их при копировании не должно быть легко.
func WebhookSigningSecret(signingKey []byte, userID uuid.UUID, url string) string {
	return "whsec_" + deriveWebhookValue(signingKey, webhookSignNamespace, userID, url)
}

// SignWebhookPayload собирает подписываемую строку из служебных заголовков и
// сырого тела.
//
// Заголовки входят в подпись намеренно: приёмник роутит по X-Webhook-Event и
// дедуплицирует по X-Webhook-Delivery, то есть принимает на них решения. Подпиши
// мы одно тело — эти заголовки остались бы неподписанными и подменяемыми.
func SignWebhookPayload(secret, timestamp, event, delivery string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte{'.'})
	mac.Write([]byte(event))
	mac.Write([]byte{'.'})
	mac.Write([]byte(delivery))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
