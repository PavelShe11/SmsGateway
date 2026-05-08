// Package main — точка входа SMS Gateway API.
//
//	@title			SMS Gateway API
//	@version		1.0.0
//	@description	Платформа для отправки и получения SMS через Android-смартфоны.
//
//	@contact.name	SMS Gateway Support
//
//	@host		api.localhost
//	@BasePath	/
//
//	@securityDefinitions.apikey	sessionAuth
//	@in							cookie
//	@name						session
//	@description				httpOnly cookie, TTL 30 дней (sliding window)
//	@securityDefinitions.apikey	apiKeyAuth
//	@in							header
//	@name						X-Api-Key
//	@securityDefinitions.apikey	deviceToken
//	@in							header
//	@name						X-Device-Token
//	@description				Токен устройства, выдаётся при привязке через /devices/bind

package main

import (
	"os"

	"github.com/PavelShe11/SmsGateway/backend/internal/app"
	"go.uber.org/zap"
)

/*
TODO: Проверить нужны ли в приложении транзакции
TODO: Проверить нужно ли изменять индексы в БД
*/

func main() {
	if err := app.New().Run(); err != nil {
		zap.L().Error("ошибка приложения", zap.Error(err))
		os.Exit(1)
	}
}
