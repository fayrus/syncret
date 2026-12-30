package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	envProvider = "SYNCRET_PROVIDER"

	envAWSSecretARN       = "SYNCRET_AWS_SECRET_ARN"
	envAWSRegion          = "SYNCRET_AWS_REGION"
	envAWSTargetSecretARN = "SYNCRET_AWS_TARGET_SECRET_ARN"
	envAWSECSForceDeploy  = "SYNCRET_AWS_ECS_FORCE_DEPLOY"
	envAWSECSCluster      = "SYNCRET_AWS_ECS_CLUSTER"
	envAWSECSServices     = "SYNCRET_AWS_ECS_SERVICES"

	envTargetSecretKeys = "SYNCRET_TARGET_SECRET_KEYS"
	envLogLevel         = "SYNCRET_LOG_LEVEL"
	envLogFormat        = "SYNCRET_LOG_FORMAT"
	envInstanceName     = "SYNCRET_INSTANCE_NAME"
	envTimezone         = "SYNCRET_TIMEZONE"

	envGChatWebhook = "SYNCRET_GCHAT_WEBHOOK"
	envSlackWebhook = "SYNCRET_SLACK_WEBHOOK"
)

type Config struct {
	Provider string

	SecretARN      string
	ECSCluster     string
	ECSServices    []string
	ECSForceDeploy bool
	AWSRegion      string

	TargetSecretARN  string
	TargetSecretKeys []string

	LogLevel  string
	LogFormat string

	InstanceName string
	Timezone     string

	GChatWebhook string
	SlackWebhook string
}

func Load() (*Config, error) {
	cfg := &Config{
		LogLevel:     envOrDefault(envLogLevel, "info"),
		LogFormat:    envOrDefault(envLogFormat, "json"),
		InstanceName: os.Getenv(envInstanceName),
		Timezone:     envOrDefault(envTimezone, "UTC"),

		Provider:   os.Getenv(envProvider),
		SecretARN:  os.Getenv(envAWSSecretARN),
		AWSRegion:  os.Getenv(envAWSRegion),
		ECSCluster: os.Getenv(envAWSECSCluster),

		TargetSecretARN: os.Getenv(envAWSTargetSecretARN),
		GChatWebhook:    os.Getenv(envGChatWebhook),
		SlackWebhook:    os.Getenv(envSlackWebhook),
	}

	var err error
	cfg.ECSForceDeploy, err = parseBoolOrDefault(envAWSECSForceDeploy, false)
	if err != nil {
		return nil, err
	}

	cfg.ECSServices = parseList(os.Getenv(envAWSECSServices))
	cfg.TargetSecretKeys = parseList(os.Getenv(envTargetSecretKeys))

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	validProviders := map[string]bool{"aws": true}
	if !validProviders[c.Provider] {
		return fmt.Errorf("config: invalid %s %q: supported values: aws", envProvider, c.Provider)
	}

	for _, r := range []struct{ name, value string }{
		{envAWSSecretARN, c.SecretARN},
		{envAWSRegion, c.AWSRegion},
	} {
		if r.value == "" {
			return fmt.Errorf("config: %s is required", r.name)
		}
	}

	if c.TargetSecretARN != "" && len(c.TargetSecretKeys) == 0 {
		return fmt.Errorf("config: %s is required when %s is set", envTargetSecretKeys, envAWSTargetSecretARN)
	}
	if c.TargetSecretARN != "" && sameSecret(c.SecretARN, c.TargetSecretARN) {
		return fmt.Errorf("config: %s must refer to a different secret than %s", envAWSTargetSecretARN, envAWSSecretARN)
	}

	if c.TargetSecretARN == "" && !c.ECSForceDeploy {
		return fmt.Errorf("config: at least one of %s or %s=true must be configured", envAWSTargetSecretARN, envAWSECSForceDeploy)
	}

	validLogLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLogLevels[c.LogLevel] {
		return fmt.Errorf("config: invalid %s %q: must be debug, info, warn, or error", envLogLevel, c.LogLevel)
	}
	validLogFormats := map[string]bool{"json": true, "text": true}
	if !validLogFormats[c.LogFormat] {
		return fmt.Errorf("config: invalid %s %q: must be json or text", envLogFormat, c.LogFormat)
	}

	if strings.ContainsAny(c.InstanceName, "\r\n") || utf8.RuneCountInString(c.InstanceName) > 64 {
		return fmt.Errorf("config: invalid %s: must be a single line of at most 64 characters", envInstanceName)
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("config: invalid %s %q: %w", envTimezone, c.Timezone, err)
	}
	if err := validateWebhookURL(envGChatWebhook, c.GChatWebhook); err != nil {
		return err
	}
	if err := validateWebhookURL(envSlackWebhook, c.SlackWebhook); err != nil {
		return err
	}

	return c.validateECSConfig()
}

func (c *Config) validateECSConfig() error {
	if !c.ECSForceDeploy {
		return nil
	}
	if c.ECSCluster == "" {
		return fmt.Errorf("config: %s is required when %s is true", envAWSECSCluster, envAWSECSForceDeploy)
	}
	if len(c.ECSServices) == 0 {
		return fmt.Errorf("config: %s is required when %s is true", envAWSECSServices, envAWSECSForceDeploy)
	}
	return nil
}

// validateWebhookURL accepts an empty value (notifications disabled) or an https URL with a host.
// The error never includes the URL: webhook URLs carry credentials in the query string.
func validateWebhookURL(name, value string) error {
	if value == "" {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("config: invalid %s: must be an https URL with a host", name)
	}
	return nil
}

// IsSourceSecret reports whether secretID names the source secret by full ARN, partial ARN, or name,
// the forms CloudTrail records for PutSecretValue depending on how the caller identified the secret.
func (c *Config) IsSourceSecret(secretID string) bool {
	return sameSecret(c.SecretARN, secretID)
}

// sameSecret reports whether target identifies sourceARN by full ARN, partial ARN, or name.
// sourceARN is the full ARN from EventBridge, so its 6-character random suffix is always present.
func sameSecret(sourceARN, target string) bool {
	if target == sourceARN {
		return true
	}
	const marker = ":secret:"
	i := strings.Index(sourceARN, marker)
	j := strings.LastIndex(sourceARN, "-")
	if i < 0 || j <= i+len(marker) || len(sourceARN)-j-1 != 6 {
		return false
	}
	partial := sourceARN[:j]
	return target == partial || target == partial[i+len(marker):]
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseList(raw string) []string {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(s); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseBoolOrDefault(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("config: invalid %s %q: must be boolean", key, v)
	}
	return b, nil
}
