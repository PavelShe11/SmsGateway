package middleware

import (
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// DeviceIDScope резолвит device_id ресурса из :device_id в пути и кладёт его в контекст под ключом
// "device_id" — handler должен брать id именно оттуда, а не парсить путь самостоятельно.
//
// Если запрос аутентифицирован device-токеном (DeviceTokenAuth уже отработал и положил "device" в
// контекст), устройство может действовать только от своего имени: id из токена должен совпадать с id
// в пути, иначе 401 — иначе одно устройство пользователя могло бы управлять другим его устройством.
// Для session/apiKey авторизации такого ограничения нет: id ресурса берётся из пути как есть,
// владение проверяется на уровне сервиса по user_id.
func DeviceIDScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		pathID, err := uuid.Parse(c.Param("device_id"))
		if err != nil {
			shared.RespondInvalidRequest(c, "invalid device_id format")
			c.Abort()
			return
		}

		if deviceVal, exists := c.Get("device"); exists {
			device := deviceVal.(*entity.Device)
			if device.ID != pathID {
				shared.RespondUnauthorized(c)
				c.Abort()
				return
			}
		}

		c.Set("device_id", pathID)
		c.Next()
	}
}
