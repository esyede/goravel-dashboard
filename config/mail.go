package config

import "github.com/goravel/framework/facades"

func init() {
	config := facades.Config()

	// Delivery driver: "smtp" sends through the SMTP settings below, "dev"
	// stores every mail as an HTML file in storage/mail (no mail server to
	// install; open the file in a browser, links work). Outside production
	// the default is "dev", in production "smtp".
	defaultDriver := "smtp"
	if config.Env("APP_ENV", "production") != "production" {
		defaultDriver = "dev"
	}

	config.Add("mail", map[string]any{
		"driver": config.Env("MAIL_DRIVER", defaultDriver),

		// SMTP Host Address
		//
		// Here you may provide the host address of the SMTP server used by your
		// applications. A default option is provided that is compatible with
		// the Mailgun mail service which will provide reliable deliveries.
		"host": config.Env("MAIL_HOST", "127.0.0.1"),

		// SMTP Host Port
		//
		// This is the SMTP port used by your application to deliver e-mails to
		// users of the application. The default matches a local SMTP catcher;
		// production values are set in Admin → Settings → System › Mail.
		"port": config.Env("MAIL_PORT", 1025),

		// --------------------------------------------------------------------------
		// Global "From" Address
		// --------------------------------------------------------------------------
		//
		// You may wish for all e-mails sent by your application to be sent from
		// the same address. Here, you may specify a name and address that is
		// used globally for all e-mails that are sent by your application.
		"from": map[string]any{
			"address": config.Env("MAIL_FROM_ADDRESS", "noreply@saas.test"),
			"name":    config.Env("MAIL_FROM_NAME", "Goravel Dashboard"),
		},

		// SMTP Server Username
		//
		// If your SMTP server requires a username for authentication, you should
		// set it here. This will get used to authenticate with your server on
		// connection. You may also set the "password" value below this one.
		"username": config.Env("MAIL_USERNAME"),

		"password": config.Env("MAIL_PASSWORD"),
	})
}
