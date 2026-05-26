package config

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                    int
	Host                    string
	Debug                   bool
	DockerURL               string
	MetadataURL             string
	MockAPI                 bool
	MockedInstanceID        string
	DefaultRole             string
	DefaultAccountID        string
	AWSAccountMap           map[string]string
	AWSRegion               string
	RoleExpirationThreshold int
	RoleMappingFile         string
	RoleReverseLookup       bool
	HostnameMatchRegex      string
	RoleSessionKey          string
	PatchECSAllowedHosts    string
}

func Load() *Config {
	return &Config{
		Port:                    intEnv("PORT", 8000),
		Host:                    strEnv("HOST", "0.0.0.0"),
		Debug:                   boolEnv("DEBUG", false),
		DockerURL:               strEnv("DOCKER_URL", "unix:///var/run/docker.sock"),
		MetadataURL:             strEnv("METADATA_URL", "http://169.254.169.254"),
		MockAPI:                 boolEnv("MOCK_API", false),
		MockedInstanceID:        strEnv("MOCKED_INSTANCE_ID", "mockedid"),
		DefaultRole:             strEnv("DEFAULT_ROLE", ""),
		DefaultAccountID:        strEnv("DEFAULT_ACCOUNT_ID", ""),
		AWSAccountMap:           jsonMapEnv("AWS_ACCOUNT_MAP", map[string]string{}),
		AWSRegion:               strEnv("AWS_REGION", ""),
		RoleExpirationThreshold: intEnv("ROLE_EXPIRATION_THRESHOLD", 15),
		RoleMappingFile:         strEnv("ROLE_MAPPING_FILE", ""),
		RoleReverseLookup:       boolEnv("ROLE_REVERSE_LOOKUP", false),
		HostnameMatchRegex:      strEnv("HOSTNAME_MATCH_REGEX", "^.*$"),
		RoleSessionKey:          strEnv("ROLE_SESSION_KEY", ""),
		PatchECSAllowedHosts:    strEnv("PATCH_ECS_ALLOWED_HOSTS", ""),
	}
}

func strEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func boolEnv(key string, defaultVal bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	lower := strings.ToLower(v)
	if lower == "false" || lower == "0" || lower == "" {
		return false
	}
	return true
}

func intEnv(key string, defaultVal int) int {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return defaultVal
	}
	return i
}

func jsonMapEnv(key string, defaultVal map[string]string) map[string]string {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	m := make(map[string]string)
	if err := json.Unmarshal([]byte(v), &m); err != nil {
		return defaultVal
	}
	return m
}
