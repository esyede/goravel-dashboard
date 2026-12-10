package jobs

import (
	"errors"
	"net"
	"net/textproto"
	"strings"
	"testing"
)

// Only a final "no such mailbox" suppresses an address: policy refusals
// (5.7.x) and temporary errors do not.
func TestRecipientRejection(t *testing.T) {
	cases := []struct {
		err      error
		suppress bool
	}{
		{&textproto.Error{Code: 550, Msg: "5.1.1 <a@b.test>: Recipient address rejected: User unknown"}, true},
		{&textproto.Error{Code: 550, Msg: "No such user here"}, true},
		{&textproto.Error{Code: 553, Msg: "5.1.3 Bad recipient address syntax"}, true},
		{&textproto.Error{Code: 551, Msg: "User not local"}, true},
		{&textproto.Error{Code: 550, Msg: "5.7.1 Service unavailable; client host blocked"}, false},
		{&textproto.Error{Code: 552, Msg: "5.2.2 Mailbox full"}, false},
		{&textproto.Error{Code: 450, Msg: "4.2.1 Try again later"}, false},
		{errors.New("connection reset"), false},
	}
	for _, c := range cases {
		got := recipientRejection("a@b.test", c.err)
		if (got != nil) != c.suppress {
			t.Errorf("%v: suppress = %v, want %v", c.err, got != nil, c.suppress)
		}
	}
}

// Only a server on this machine may take mail without TLS.
func TestIsLoopback(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "127.0.0.2", "::1", "[::1]"} {
		if !isLoopback(host) {
			t.Errorf("%s: want loopback", host)
		}
	}
	for _, host := range []string{"smtp.example.com", "10.0.0.5", "localhost.evil.test", "0.0.0.0"} {
		if isLoopback(host) {
			t.Errorf("%s: want remote", host)
		}
	}
}

// A server that took the message but drops the line at QUIT delivered it:
// the send succeeds, so the job is not retried into a second copy.
func TestQuitFailureAfterDataIsDelivered(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		text := textproto.NewConn(conn)
		_ = text.PrintfLine("220 localhost ready")
		inData := false
		for {
			line, err := text.ReadLine()
			if err != nil {
				return
			}
			switch {
			case inData && line == ".":
				inData = false
				_ = text.PrintfLine("250 queued")
			case inData:
			case strings.HasPrefix(line, "EHLO"):
				_ = text.PrintfLine("250 localhost")
			case line == "DATA":
				inData = true
				_ = text.PrintfLine("354 go ahead")
			case line == "QUIT":
				return
			default:
				_ = text.PrintfLine("250 OK")
			}
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	settings := SMTP{Host: "127.0.0.1", Port: port, FromAddress: "app@example.com", FromName: "App"}
	if err := sendSMTP(settings, "taylor@example.com", "Hello", "<p>Hi</p>"); err != nil {
		t.Fatalf("delivered mail reported as failed: %v", err)
	}
}
