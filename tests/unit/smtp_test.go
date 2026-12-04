package unit

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goravel/app/jobs"
	_ "goravel/tests"
)

// fakeSMTP answers just enough SMTP to accept one mail; stall makes it
// accept the connection and never greet.
func fakeSMTP(t *testing.T, stall bool) (int, func() string) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	var mu sync.Mutex
	var data strings.Builder
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		if stall {
			time.Sleep(5 * time.Second)
			return
		}
		reader := bufio.NewReader(conn)
		write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
		write("220 fake ESMTP")
		inData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					write("250 queued")
					continue
				}
				mu.Lock()
				data.WriteString(line)
				mu.Unlock()
				continue
			}
			switch command := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(command, "EHLO"):
				write("250-fake")
				write("250 8BITMIME")
			case command == "DATA":
				inData = true
				write("354 go on")
			case command == "QUIT":
				write("221 bye")
				return
			default:
				write("250 ok")
			}
		}
	}()

	return listener.Addr().(*net.TCPAddr).Port, func() string {
		mu.Lock()
		defer mu.Unlock()
		return data.String()
	}
}

func useSMTP(t *testing.T, port int) {
	config := facades.Config()
	driver := config.Get("mail.driver")
	original := jobs.SMTPSettings
	t.Cleanup(func() {
		config.Add("mail.driver", driver)
		jobs.SMTPSettings = original
	})
	config.Add("mail.driver", "smtp")
	jobs.SMTPSettings = func() jobs.SMTP {
		return jobs.SMTP{Host: "127.0.0.1", Port: port, FromAddress: "app@example.com", FromName: "App"}
	}
}

func TestDeliverOverSMTP(t *testing.T) {
	port, received := fakeSMTP(t, false)
	useSMTP(t, port)

	require.NoError(t, jobs.Deliver("ayu@example.com", "Hello", "<p>Hi Ayu</p>"))
	assert.Eventually(t, func() bool { return strings.Contains(received(), "Hi Ayu") }, time.Second, 10*time.Millisecond)
	assert.Contains(t, received(), "Subject: Hello")
	assert.Contains(t, received(), `From: "App" <app@example.com>`)
}

// A server that accepts and stalls fails the attempt (to be retried) instead
// of holding the worker forever.
func TestDeliverGivesUpOnAStalledServer(t *testing.T) {
	port, _ := fakeSMTP(t, true)
	useSMTP(t, port)
	saved := jobs.SMTPSendTimeout
	jobs.SMTPSendTimeout = 300 * time.Millisecond
	defer func() { jobs.SMTPSendTimeout = saved }()

	started := time.Now()
	assert.Error(t, jobs.Deliver("ayu@example.com", "Hello", "<p>Hi</p>"))
	assert.Less(t, time.Since(started), 2*time.Second)
}
