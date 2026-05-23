package sender

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/smtp"
	"sync"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"go.uber.org/zap"
)

type emailJob struct {
	to, code string
}

type Email struct {
	cfg   config.SMTPConfig
	log   *zap.Logger
	debug bool
	queue chan emailJob
	wg    sync.WaitGroup
}

func NewEmail(cfg config.SMTPConfig, log *zap.Logger, debug bool) *Email {
	s := &Email{
		cfg:   cfg,
		log:   log,
		debug: debug,
		queue: make(chan emailJob, 100),
	}
	s.wg.Add(1)
	go s.worker()
	return s
}

func (s *Email) SendOTP(_ context.Context, to, code string) error {
	if s.debug {
		s.log.Warn("DEBUG MODE: OTP code (email not sent)",
			zap.String("to", to),
			zap.String("code", code),
		)
		return nil
	}

	select {
	case s.queue <- emailJob{to, code}:
		return nil
	default:
		return fmt.Errorf("email queue is full")
	}
}

func (s *Email) Close() {
	close(s.queue)
	s.wg.Wait()
}

func (s *Email) worker() {
	defer s.wg.Done()

	var client *smtp.Client
	defer func() {
		if client != nil {
			_ = client.Quit()
		}
	}()

	for job := range s.queue {
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			client, err = s.ensureConnection(client)
			if err != nil {
				s.log.Error("smtp connect failed", zap.Int("attempt", attempt), zap.Error(err))
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			if err = s.sendViaClient(client, job); err != nil {
				s.log.Error("smtp send failed", zap.Int("attempt", attempt), zap.Error(err))
				_ = client.Close()
				client = nil
				continue
			}
			break
		}
		if err != nil {
			s.log.Error("failed to send OTP email after 3 attempts",
				zap.String("to", job.to),
				zap.Error(err),
			)
		}
	}
}

func (s *Email) ensureConnection(client *smtp.Client) (*smtp.Client, error) {
	if client != nil {
		if err := client.Noop(); err == nil {
			return client, nil
		}
		_ = client.Close()
	}
	return s.connect()
}

func (s *Email) connect() (*smtp.Client, error) {
	addr := fmt.Sprintf("%s:%s", s.cfg.Host, s.cfg.Port)
	client, err := smtp.Dial(addr)
	if err != nil {
		return nil, fmt.Errorf("smtp dial: %w", err)
	}

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{ServerName: s.cfg.Host}
		if err := client.StartTLS(tlsCfg); err != nil {
			_ = client.Close()
			return nil, fmt.Errorf("starttls: %w", err)
		}
	}

	auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	if err := client.Auth(auth); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("smtp auth: %w", err)
	}

	return client, nil
}

func (s *Email) sendViaClient(client *smtp.Client, job emailJob) error {
	message := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: Ваш код подтверждения\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nВаш код: %s\r\n\r\nКод действителен 2 минуты.",
		s.cfg.From, job.to, job.code,
	)

	if err := client.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	if err := client.Rcpt(job.to); err != nil {
		return fmt.Errorf("RCPT TO: %w", err)
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	if _, err = fmt.Fprint(wc, message); err != nil {
		_ = wc.Close()
		return fmt.Errorf("write data: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("close data: %w", err)
	}
	return client.Reset()
}
