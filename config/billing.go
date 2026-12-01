package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("billing", map[string]any{
		// TriPay credentials (Merchant → API & Integration in the TriPay
		// dashboard). Secrets live only in the environment, never in the
		// database or the admin panel.
		"tripay": map[string]any{
			// sandbox | production (sandbox uses the Simulator credentials).
			"mode":          config.Env("TRIPAY_MODE", "sandbox"),
			"merchant_code": config.Env("TRIPAY_MERCHANT_CODE", ""),
			"api_key":       config.Env("TRIPAY_API_KEY", ""),
			"private_key":   config.Env("TRIPAY_PRIVATE_KEY", ""),
			// Optional override of the API base URL (tests, proxies).
			"base_url": config.Env("TRIPAY_BASE_URL", ""),
		},
		// Billing currency is fixed: TriPay settles in IDR.
		"currency": "IDR",
	})
}
