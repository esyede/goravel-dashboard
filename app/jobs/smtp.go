package jobs

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"time"

	goravelmail "github.com/goravel/framework/mail"
)

// SMTP deadlines. The framework's SMTP sender dials and talks without any:
// a server that accepts the connection and then stalls held the queue slot
// for good, and a shutdown waiting on it ended in SIGKILL with the job still
// reserved (the database queue never hands a reserved job out again).
var (
	SMTPDialTimeout = 10 * time.Second
	SMTPSendTimeout = 60 * time.Second
)

// sendSMTP delivers one HTML mail: implicit TLS on port 465, STARTTLS
// whenever the server offers it, LOGIN auth when a username is set (the
// framework's choices), all of it within SMTPSendTimeout.
func sendSMTP(settings SMTP, to, subject, html string) error {
	email := goravelmail.NewEmail()
	email.From = fmt.Sprintf("%s <%s>", settings.FromName, settings.FromAddress)
	email.To = []string{to}
	email.Subject = subject
	email.HTML = []byte(html)
	raw, err := email.Bytes()
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port))
	dialer := &net.Dialer{Timeout: SMTPDialTimeout}
	tlsConfig := &tls.Config{ServerName: settings.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if settings.Port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", addr, err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(SMTPSendTimeout)); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, settings.Host)
	if err != nil {
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer client.Close()
	if err := client.Hello("localhost"); err != nil {
		return err
	}
	if settings.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}
	if settings.Username != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(goravelmail.LoginAuth(settings.Username, settings.Password)); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
	}

	if err := client.Mail(settings.FromAddress); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(raw); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}
