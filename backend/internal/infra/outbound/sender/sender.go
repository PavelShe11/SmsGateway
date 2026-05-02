package sender

import (
	"context"
	"fmt"
	"strconv"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"go.uber.org/zap"
	gomail "gopkg.in/gomail.v2"
)

type Email struct {
	cfg   config.SMTPConfig
	log   *zap.Logger
	debug bool
}

func NewEmail(cfg config.SMTPConfig, log *zap.Logger, debug bool) *Email {
	return &Email{cfg: cfg, log: log, debug: debug}
}

func (s *Email) SendOTP(_ context.Context, to, code string) error {
	if s.debug {
		s.log.Warn("DEBUG MODE: OTP code (email not sent)",
			zap.String("to", to),
			zap.String("code", code),
		)
		return nil
	}

	s.log.Info("sending OTP email", zap.String("to", to))

	m := gomail.NewMessage()
	m.SetHeader("From", s.cfg.From)
	m.SetHeader("To", to)
	m.SetHeader("Subject", "Ваш код подтверждения")
	m.SetBody("text/plain", fmt.Sprintf("Ваш код: %s\n\nКод действителен 2 минуты.", code))

	port, err := strconv.Atoi(s.cfg.Port)
	if err != nil {
		return err
	}

	d := gomail.NewDialer(s.cfg.Host, port, s.cfg.Username, s.cfg.Password)
	if err := d.DialAndSend(m); err != nil {
		s.log.Error("failed to send OTP email", zap.String("to", to), zap.Error(err))
		return err
	}

	s.log.Info("OTP email sent successfully", zap.String("to", to))
	return nil
}
