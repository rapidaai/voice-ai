// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/spf13/viper"
	"github.com/stripe/stripe-go/v83"
)

const baseWebYAML = `
service_name: "web-api"
service_id: 9001
host: "0.0.0.0"
port: 9001
log_level: "debug"
secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
env: "development"

postgres:
  host: "localhost"
  port: 5432
  db_name: "web_db"
  auth:
    user: "rapida_user"
    password: "rapida_db_password"
  max_open_connection: 10
  max_ideal_connection: 10
  ssl_mode: "disable"

redis:
  host: "localhost"
  port: 6379
  db: 0
  max_connection: 5
  auth:
    user: ""
    password: ""

asset_store:
  storage_type: "local"
  storage_path_prefix: "/tmp/rapida-data/assets/web"

oauth2:
  google_client_id: "google-client-id"
  google_client_secret: "google-client-secret"

integration:
  host: "localhost:9004"
endpoint:
  host: "localhost:9005"
assistant:
  host: "localhost:9007"
web:
  host: "localhost:9001"
document:
  host: "http://localhost:9010"
ui:
  host: "http://localhost:3000"
`

func TestInitConfigDoesNotExposeMalformedAuthenticationSecret(t *testing.T) {
	const secret = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	path := filepath.Join(t.TempDir(), "web.yaml")
	if err := os.WriteFile(path, []byte("secret: *"+secret+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENV_PATH", path)
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	_, err := InitConfig()
	if err == nil {
		t.Fatal("InitConfig() error = nil")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(output.String(), secret) {
		t.Fatal("InitConfig() exposed the authentication secret")
	}
}

func TestInitConfig(t *testing.T) {
	configPath := filepath.Join(os.TempDir(), "web_test.yaml")
	err := os.WriteFile(configPath, []byte(baseWebYAML), 0o644)
	if err != nil {
		t.Fatalf("Failed to create mock config file: %v", err)
	}
	defer os.Remove(configPath)

	os.Setenv("ENV_PATH", configPath)
	defer os.Unsetenv("ENV_PATH")

	vConfig, err := InitConfig()
	if err != nil {
		t.Fatalf("InitConfig returned an error: %v", err)
	}
	if vConfig == nil {
		t.Fatalf("vConfig is nil")
	}
	if vConfig.ConfigFileUsed() != configPath {
		t.Errorf("Expected config file used to be %v, but got %v", configPath, vConfig.ConfigFileUsed())
	}

	appConfig, err := GetApplicationConfig(vConfig)
	if err != nil {
		t.Fatalf("GetApplicationConfig returned an error: %v", err)
	}
	if appConfig.PostgresConfig.DBName != "web_db" {
		t.Errorf("Expected PostgresConfig.DBName to be 'web_db', but got %v", appConfig.PostgresConfig.DBName)
	}
	if appConfig.Assistant.Host != "localhost:9007" {
		t.Errorf("Expected Assistant.Host to be 'localhost:9007', but got %v", appConfig.Assistant.Host)
	}
}

func TestInitConfigKeepsPathOnOneLogLine(t *testing.T) {
	for _, name := range []string{"web.yaml", "web\nforged\rentry.yaml"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(baseWebYAML), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("ENV_PATH", path)
			var output bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(previous)

			v, err := InitConfig()
			if err != nil {
				t.Fatal(err)
			}
			if v.ConfigFileUsed() != path {
				t.Fatal("configuration path changed")
			}
			if strings.Count(output.String(), "\n") != 1 || strings.Contains(output.String(), "\r") {
				t.Fatalf("configuration path broke the log line: %q", output.String())
			}
		})
	}
}

func TestGetApplicationConfig(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(baseWebYAML)); err != nil {
		t.Fatalf("ReadConfig returned an error: %v", err)
	}

	appConfig, err := GetApplicationConfig(v)
	if err != nil {
		t.Fatalf("GetApplicationConfig returned an error: %v", err)
	}
	if appConfig == nil {
		t.Fatalf("appConfig is nil")
	}
	if appConfig.ServiceID != 9001 {
		t.Fatalf("ServiceID = %d, want 9001", appConfig.ServiceID)
	}

	if appConfig.Name != "web-api" {
		t.Errorf("Expected ServiceName to be 'web-api', but got %v", appConfig.Name)
	}
	if appConfig.PostgresConfig.Host != "localhost" {
		t.Errorf("Expected PostgresConfig.Host to be 'localhost', but got %v", appConfig.PostgresConfig.Host)
	}
	if appConfig.PostgresConfig.DBName != "web_db" {
		t.Errorf("Expected PostgresConfig.DBName to be 'web_db', but got %v", appConfig.PostgresConfig.DBName)
	}
	if appConfig.RedisConfig.Host != "localhost" || appConfig.RedisConfig.Port != 6379 {
		t.Errorf("Redis Config mismatch: Host=%v, Port=%v", appConfig.RedisConfig.Host, appConfig.RedisConfig.Port)
	}
	if appConfig.AssetStoreConfig.StoragePathPrefix != "/tmp/rapida-data/assets/web" {
		t.Errorf("Expected AssetStoreConfig.StoragePathPrefix to be /tmp/rapida-data/assets/web, but got %v", appConfig.AssetStoreConfig.StoragePathPrefix)
	}

	if appConfig.Document.Host != "http://localhost:9010" {
		t.Errorf("Expected Document.Host to be 'http://localhost:9010', but got %v", appConfig.Document.Host)
	}
	if appConfig.Integration.Host != "localhost:9004" {
		t.Errorf("Expected Integration.Host to be 'localhost:9004', but got %v", appConfig.Integration.Host)
	}
	if appConfig.Endpoint.Host != "localhost:9005" {
		t.Errorf("Expected Endpoint.Host to be 'localhost:9005', but got %v", appConfig.Endpoint.Host)
	}
	if appConfig.Assistant.Host != "localhost:9007" {
		t.Errorf("Expected Assistant.Host to be 'localhost:9007', but got %v", appConfig.Assistant.Host)
	}
	if appConfig.Ui.Host != "http://localhost:3000" {
		t.Errorf("Expected Ui.Host to be 'http://localhost:3000', but got %v", appConfig.Ui.Host)
	}
}

func TestGetApplicationConfigRejectsMissingServiceID(t *testing.T) {
	vConfig := viper.New()
	vConfig.SetConfigType("yaml")
	configYAML := strings.Replace(baseWebYAML, "service_id: 9001\n", "", 1)
	if err := vConfig.ReadConfig(strings.NewReader(configYAML)); err != nil {
		t.Fatalf("ReadConfig returned an error: %v", err)
	}
	if _, err := GetApplicationConfig(vConfig); err == nil {
		t.Fatal("GetApplicationConfig() error = nil")
	}
}

func TestGetApplicationConfigRejectsInvalidAuthenticationSecret(t *testing.T) {
	vConfig := viper.New()
	vConfig.SetConfigType("yaml")
	configYAML := strings.Replace(baseWebYAML, `secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="`, `secret: "rpd_pks"`, 1)
	if err := vConfig.ReadConfig(strings.NewReader(configYAML)); err != nil {
		t.Fatalf("ReadConfig returned an error: %v", err)
	}
	if _, err := GetApplicationConfig(vConfig); err == nil {
		t.Fatal("GetApplicationConfig() error = nil")
	}
}

func TestGetApplicationConfigDoesNotExposeMalformedAuthenticationSecret(t *testing.T) {
	const secret = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	vConfig := viper.New()
	vConfig.SetConfigType("yaml")
	configYAML := strings.Replace(baseWebYAML, `secret: "`+secret+`"`, "secret:\n  - \""+secret+"\"", 1)
	if err := vConfig.ReadConfig(strings.NewReader(configYAML)); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	_, err := GetApplicationConfig(vConfig)
	if err == nil {
		t.Fatal("GetApplicationConfig() error = nil")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(output.String(), secret) {
		t.Fatal("GetApplicationConfig() exposed the authentication secret")
	}
}

func TestGetApplicationConfigServiceAssertionSettings(t *testing.T) {
	for name, test := range map[string]struct {
		settings string
		wantErr  bool
	}{
		"empty": {`service_assertion: {}`, true},
		"null":  {`service_assertion: null`, false},
		"old only": {`service_assertion:
  private_key_file: "/run/secrets/web-service-assertion-key"
  trusted_public_keys: ["legacy"]`, true},
		"mixed": {`service_assertion:
  key_file: "/run/secrets/internal-service-assertion-key"
  private_key_file: "/run/secrets/web-service-assertion-key"`, true},
		"unknown": {`service_assertion:
  key_file: "/run/secrets/internal-service-assertion-key"
  unexpected: true`, true},
	} {
		t.Run(name, func(t *testing.T) {
			vConfig := viper.New()
			vConfig.SetConfigType("yaml")
			configYAML := baseWebYAML + "\n" + test.settings
			if err := vConfig.ReadConfig(strings.NewReader(configYAML)); err != nil {
				t.Fatal(err)
			}
			app, err := GetApplicationConfig(vConfig)
			if (err != nil) != test.wantErr {
				t.Fatalf("GetApplicationConfig() error = %v, wantErr = %v", err, test.wantErr)
			}
			if !test.wantErr && app == nil {
				t.Fatal("GetApplicationConfig() returned no application configuration")
			}
		})
	}
}

func TestBillingConfigurationDefaultsToDisabledLocalReads(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(baseWebYAML)); err != nil {
		t.Fatal(err)
	}
	app, err := GetApplicationConfig(v)
	if err != nil {
		t.Fatal(err)
	}
	if app.BillingConfig != nil {
		t.Fatal("omitted billing configuration was not left unset")
	}
}

func TestBillingConfigurationIsOptional(t *testing.T) {
	for _, settings := range []string{"billing: null", "billing: {}"} {
		t.Run(settings, func(t *testing.T) {
			v := viper.New()
			v.SetConfigType("yaml")
			if err := v.ReadConfig(strings.NewReader(baseWebYAML + "\n" + settings)); err != nil {
				t.Fatal(err)
			}
			app, err := GetApplicationConfig(v)
			if err != nil {
				t.Fatal(err)
			}
			if billing := app.BillingConfig; billing != nil && (billing.Stripe != nil || billing.Razorpay != nil) {
				t.Fatal("optional billing configuration enabled a gateway or created credentials")
			}
		})
	}
}

func TestBillingConfigurationPreservesRazorpaySettings(t *testing.T) {
	for _, livemode := range []bool{false, true} {
		v := viper.New()
		v.SetConfigType("yaml")
		if err := v.ReadConfig(strings.NewReader(baseWebYAML)); err != nil {
			t.Fatal(err)
		}
		v.Set("billing.provider", "razorpay")
		v.Set("billing.razorpay.key_id", "rzp_test_config_private")
		v.Set("billing.razorpay.key_secret", "razorpay_config_private")
		v.Set("billing.razorpay.webhook_secret", "razorpay_webhook_private")
		v.Set("billing.razorpay.livemode", livemode)
		app, err := GetApplicationConfig(v)
		if err != nil {
			t.Fatal(err)
		}
		billing := app.BillingConfig
		if billing == nil || billing.Provider != "razorpay" || billing.Razorpay == nil || billing.Stripe != nil {
			t.Fatal("Razorpay configuration changed provider selection")
		}
		razorpay := billing.Razorpay
		if razorpay.KeyID != "rzp_test_config_private" || razorpay.KeySecret != "razorpay_config_private" || razorpay.WebhookSecret != "razorpay_webhook_private" || razorpay.Livemode != livemode {
			t.Fatal("Razorpay configuration did not retain credentials or account mode")
		}
		encoded, err := json.Marshal(app)
		if err != nil {
			t.Fatal(err)
		}
		for _, credential := range []string{razorpay.KeyID, razorpay.KeySecret, razorpay.WebhookSecret} {
			if strings.Contains(string(encoded), credential) {
				t.Fatal("application configuration JSON exposed Razorpay credentials")
			}
		}
	}
}

func TestBillingConfigurationPreservesStripeSelectionAndMode(t *testing.T) {
	for _, livemode := range []bool{false, true} {
		v := viper.New()
		v.SetConfigType("yaml")
		if err := v.ReadConfig(strings.NewReader(baseWebYAML)); err != nil {
			t.Fatal(err)
		}
		v.Set("billing.provider", "stripe")
		v.Set("billing.stripe.secret_key", "sk_test_config_private")
		v.Set("billing.stripe.webhook_secret", "whsec_config_private")
		v.Set("billing.stripe.api_version", stripe.APIVersion)
		v.Set("billing.stripe.livemode", livemode)
		v.Set("env", strings.Repeat("e", 255))
		app, err := GetApplicationConfig(v)
		if err != nil {
			t.Fatal(err)
		}
		billing := app.BillingConfig
		if billing == nil || billing.Provider != "stripe" || billing.Stripe == nil || billing.Stripe.Livemode != livemode || billing.Stripe.APIVersion != stripe.APIVersion {
			t.Fatal("provider, explicit mode or API version changed")
		}
		if billing.Stripe.SecretKey != "sk_test_config_private" || billing.Stripe.WebhookSecret != "whsec_config_private" {
			t.Fatal("private provider configuration was not retained")
		}
		encoded, err := json.Marshal(billing)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), billing.Stripe.SecretKey) || strings.Contains(string(encoded), billing.Stripe.WebhookSecret) {
			t.Fatal("billing JSON exposed provider credentials")
		}
	}
}

func TestBillingConfigurationUsesStandardValidationWithoutExposingSecrets(t *testing.T) {
	const secretKey = "sk_test_config_private"
	const webhookSecret = "whsec_config_private"
	for _, test := range []struct {
		name    string
		changes map[string]any
		wantErr bool
	}{
		{"missing provider", map[string]any{"billing.provider": nil}, false},
		{"unsupported provider", map[string]any{"billing.provider": "razorpay"}, false},
		{"wrong provider case", map[string]any{"billing.provider": "Stripe"}, false},
		{"missing secret", map[string]any{"billing.stripe.secret_key": nil}, false},
		{"blank secret", map[string]any{"billing.stripe.secret_key": " "}, false},
		{"padded secret", map[string]any{"billing.stripe.secret_key": " " + secretKey}, false},
		{"malformed secret", map[string]any{"billing.stripe.secret_key": []string{secretKey}}, true},
		{"malformed Razorpay secret", map[string]any{"billing.razorpay.key_secret": []string{secretKey}}, true},
		{"malformed Razorpay webhook secret", map[string]any{"billing.razorpay.webhook_secret": []string{webhookSecret}}, true},
		{"missing webhook secret", map[string]any{"billing.stripe.webhook_secret": nil}, false},
		{"wrong webhook secret", map[string]any{"billing.stripe.webhook_secret": "not-a-signing-secret"}, false},
		{"empty webhook secret", map[string]any{"billing.stripe.webhook_secret": "whsec_"}, false},
		{"padded webhook secret", map[string]any{"billing.stripe.webhook_secret": webhookSecret + " "}, false},
		{"missing API pin", map[string]any{"billing.stripe.api_version": nil}, false},
		{"wrong API pin", map[string]any{"billing.stripe.api_version": "2020-08-27"}, false},
		{"missing mode", map[string]any{"billing.stripe.livemode": nil}, false},
		{"zero service identity", map[string]any{"service_id": 0}, true},
		{"negative service identity", map[string]any{"service_id": -1}, false},
		{"oversized service identity", map[string]any{"service_id": uint64(math.MaxInt64) + 1}, false},
		{"empty environment", map[string]any{"env": ""}, true},
		{"padded environment", map[string]any{"env": " production"}, false},
		{"oversized environment", map[string]any{"env": strings.Repeat("e", 256)}, false},
		{"NUL environment", map[string]any{"env": "test\x00deployment"}, false},
		{"invalid UTF8 environment", map[string]any{"env": string([]byte{0xff})}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings := map[string]any{
				"billing.provider": "stripe", "billing.stripe.secret_key": secretKey,
				"billing.stripe.webhook_secret": webhookSecret, "billing.stripe.api_version": stripe.APIVersion, "billing.stripe.livemode": false,
			}
			for key, value := range test.changes {
				if value == nil {
					delete(settings, key)
				} else {
					settings[key] = value
				}
			}
			v := viper.New()
			v.SetConfigType("yaml")
			if err := v.ReadConfig(strings.NewReader(baseWebYAML)); err != nil {
				t.Fatal(err)
			}
			for key, value := range settings {
				v.Set(key, value)
			}
			var output bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(previous)
			app, err := GetApplicationConfig(v)
			if test.wantErr {
				var invalid pkg_errors.ApplicationConfigurationInvalidError
				if app != nil || !errors.As(err, &invalid) {
					t.Fatalf("invalid configuration returned app=%v error=%v", app != nil, err)
				}
			} else if app == nil || err != nil {
				t.Fatalf("configuration decoding returned app=%v error=%v", app != nil, err)
			}
			for _, secret := range []string{secretKey, webhookSecret} {
				if (err != nil && strings.Contains(err.Error(), secret)) || strings.Contains(output.String(), secret) {
					t.Fatal("configuration decoding exposed a provider credential")
				}
			}
		})
	}
}
