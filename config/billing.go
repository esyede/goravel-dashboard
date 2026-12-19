package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("billing", map[string]any{
		// TriPay credentials are saved in Settings › Features › Billing.
		"tripay": map[string]any{
			// Optional override of the API base URL (tests, proxies).
			"base_url": config.Env("TRIPAY_BASE_URL", ""),
		},
		// Billing currency is fixed: TriPay settles in IDR.
		"currency": "IDR",
	})
}
