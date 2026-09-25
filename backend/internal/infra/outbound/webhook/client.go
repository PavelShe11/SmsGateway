package webhook

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

// ErrBlockedAddress — адрес отвергнут гардом. Наружу причина не выносится
// (см. WebhookService.Verify): пользователю приходит общий отказ.
var ErrBlockedAddress = errors.New("address is not allowed")

const (
	dialTimeout    = 5 * time.Second
	requestTimeout = 10 * time.Second
)

// NewClient собирает HTTP-клиент, которым ходят и верификация, и доставка.
func NewClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || isBlockedIP(ip) {
				return ErrBlockedAddress
			}
			return nil
		}
	}
	return &http.Client{
		Timeout:   requestTimeout,
		Transport: &http.Transport{DialContext: dialer.DialContext},
		// Редиректы не ходим: публичный URL, отвечающий 302 на приватный адрес,
		// иначе обошёл бы гард — редирект уходит уже новым соединением. 3xx
		// возвращается вызывающему как обычный ответ и успехом не считается.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// isBlockedIP опирается на stdlib: IsPrivate закрывает 10/8, 172.16/12,
// 192.168/16 и fc00::/7, IsLoopback — 127/8 и ::1, IsLinkLocalUnicast — 
// 169.254/16 и fe80::/10, IsUnspecified — 0.0.0.0 и ::. Вручную остаётся
// только CGNAT-диапазон 100.64/10, которого в stdlib нет.
func isBlockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() {
		return true
	}
	return cgnat.Contains(ip)
}

var _, cgnat, _ = net.ParseCIDR("100.64.0.0/10")
