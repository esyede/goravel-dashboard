package jobs

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	goravelmail "github.com/goravel/framework/mail"
)

// SMTP deadlines. The framework's SMTP sender dials and talks without any:
// a server that accepts the connection and then stalls held the queue slot
// for good, and a shutdown waiting on it ended in SIGKILL with the job still
// reserved. Together they must stay below the queue's retry_after
// (config/queue.go), or a mail being sent is handed out twice.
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
	// A relay reached in the clear would expose the password and every
	// sign-in link to the network; only a server on this machine may go
	// without TLS.
	if settings.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		} else if !isLoopback(settings.Host) {
			return fmt.Errorf("smtp: %s does not offer STARTTLS", addr)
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
		if rejected := recipientRejection(to, err); rejected != nil {
			return rejected
		}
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
	// The server took the message at the end of DATA: a failed QUIT must
	// not fail the job, or its retry would deliver the mail again.
	_ = client.Quit()

	return nil
}

// RecipientRejectedError is a mail server's final "no" to one address: the
// mailbox does not exist (or cannot exist). Trying again cannot help, so
// the job is not retried and the address is suppressed (OnRecipientRejected).
type RecipientRejectedError struct {
	To     string
	Reason string
}

func (r *RecipientRejectedError) Error() string {
	return fmt.Sprintf("smtp: %s rejected: %s", r.To, r.Reason)
}

// recipientRejection reads an RCPT TO refusal: 550, 551 or 553 say the
// mailbox is unknown or unusable, unless the enhanced status code puts the
// blame elsewhere. 5.7.x is policy (the sender is blocked, a spam
// filter): the address is fine, so it is not suppressed. Temporary (4xx)
// and other errors are retried as before.
func recipientRejection(to string, err error) *RecipientRejectedError {
	var reply *textproto.Error
	if !errors.As(err, &reply) {
		return nil
	}
	if reply.Code != 550 && reply.Code != 551 && reply.Code != 553 {
		return nil
	}
	message := strings.TrimSpace(reply.Msg)
	if strings.HasPrefix(message, "5.") && !strings.HasPrefix(message, "5.1.") {
		return nil
	}

	return &RecipientRejectedError{To: to, Reason: fmt.Sprintf("%d %s", reply.Code, message)}
}

func isLoopback(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
