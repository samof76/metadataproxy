package roles

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/docker"
)

var reIAMArn = regexp.MustCompile(`arn:aws:iam::(\d+):role/(.*)`)

type RoleParams struct {
	Name        string
	AccountID   string
	ExternalID  string
	SessionName string
}

type cachedRole struct {
	result *sts.AssumeRoleOutput
	expiry time.Time
}

type Service struct {
	cfg              *config.Config
	docker           *docker.Client
	stsClient        *sts.Client
	iamClient        *iam.Client
	roleCache        map[string]*cachedRole
	roleCacheMu      sync.RWMutex
	containerMapping map[string]string
	containerMu      sync.RWMutex
	roleMappings     map[string]interface{}
}

func NewService(cfg *config.Config) (*Service, error) {
	s := &Service{
		cfg:              cfg,
		roleCache:        make(map[string]*cachedRole),
		containerMapping: make(map[string]string),
	}

	if cfg.RoleMappingFile != "" {
		data, err := os.ReadFile(cfg.RoleMappingFile)
		if err != nil {
			return nil, fmt.Errorf("reading role mapping file: %w", err)
		}
		var m map[string]interface{}
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("parsing role mapping file: %w", err)
		}
		s.roleMappings = m
	}

	if !cfg.MockAPI {
		var err error
		s.docker, err = docker.NewClient(cfg.DockerURL)
		if err != nil {
			return nil, fmt.Errorf("creating docker client: %w", err)
		}
	}

	ctx := context.Background()
	var awsCfg aws.Config
	var err error
	if cfg.AWSRegion != "" {
		awsCfg, err = awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.AWSRegion))
	} else {
		awsCfg, err = awsconfig.LoadDefaultConfig(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}

	if cfg.AWSRegion != "" {
		s.stsClient = sts.NewFromConfig(awsCfg, func(o *sts.Options) {
			o.BaseEndpoint = aws.String(fmt.Sprintf("https://sts.%s.amazonaws.com", cfg.AWSRegion))
		})
	} else {
		s.stsClient = sts.NewFromConfig(awsCfg)
	}
	s.iamClient = iam.NewFromConfig(awsCfg)

	return s, nil
}

func (s *Service) GetRoleParamsFromIP(ctx context.Context, ip string, requestedRole string) (*RoleParams, error) {
	params := &RoleParams{}
	var roleName string

	if s.cfg.RoleMappingFile != "" {
		role, ok := s.roleMappings[ip]
		if !ok {
			roleName = s.cfg.DefaultRole
		} else {
			switch v := role.(type) {
			case map[string]interface{}:
				if n, ok := v["name"].(string); ok {
					params.Name = n
				}
				if a, ok := v["account_id"].(string); ok {
					params.AccountID = a
				}
				if e, ok := v["external_id"].(string); ok {
					params.ExternalID = e
				}
				if sn, ok := v["session_name"].(string); ok {
					params.SessionName = sn
				}
			case string:
				roleName = v
			}
		}
	} else {
		ctr, err := s.findContainer(ctx, ip)
		if err != nil {
			slog.Error("finding container", "ip", ip, "error", err)
			roleName = s.cfg.DefaultRole
		} else if ctr == nil {
			roleName = s.cfg.DefaultRole
		} else {
			env := ctr.Config.Env
			for _, e := range env {
				key, val := splitEnvVar(e)
				if key == "IAM_ROLE" {
					m := reIAMArn.FindStringSubmatch(val)
					if m != nil {
						val = fmt.Sprintf("%s@%s", m[2], m[1])
					}
					roleName = val
				} else if key == "IAM_EXTERNAL_ID" {
					params.ExternalID = val
				}
			}
			if roleName == "" {
				slog.Debug("IAM_ROLE not found, using DEFAULT_ROLE", "default", s.cfg.DefaultRole)
				roleName = s.cfg.DefaultRole
			}

			if s.cfg.RoleSessionKey != "" {
				skey := s.cfg.RoleSessionKey
				var sval string
				if strings.HasPrefix(skey, "Env:") {
					skey = skey[4:]
					for _, e := range env {
						key, val := splitEnvVar(e)
						if key == skey {
							sval = val
							break
						}
					}
				} else if strings.HasPrefix(skey, "Labels:") {
					skey = skey[7:]
					if ctr.Config.Labels != nil {
						sval = ctr.Config.Labels[skey]
					}
				}
				if len(sval) > 1 {
					re := regexp.MustCompile(`[^\w+=,.@-]`)
					sval = re.ReplaceAllString(sval, "_")
					if len(sval) > 64 {
						sval = sval[:64]
					}
					params.SessionName = sval
				}
			}
		}
	}

	if roleName != "" {
		parts := strings.SplitN(roleName, "@", 2)
		params.Name = parts[0]
		if len(parts) > 1 {
			params.AccountID = parts[1]
		}
	}

	if requestedRole != "" && requestedRole != params.Name {
		return nil, ErrUnexpectedRole
	}

	return params, nil
}

func (s *Service) GetRoleInfo(ctx context.Context, params *RoleParams) (map[string]interface{}, error) {
	if params.Name == "" {
		return nil, nil
	}
	role, err := s.getAssumedRole(ctx, params)
	if err != nil {
		return nil, err
	}
	expiration := *role.Credentials.Expiration
	updated := expiration.Add(-60 * time.Minute)
	return map[string]interface{}{
		"Code":               "Success",
		"LastUpdated":        updated.UTC().Format("2006-01-02T15:04:05Z"),
		"InstanceProfileArn": *role.AssumedRoleUser.Arn,
		"InstanceProfileId":  *role.AssumedRoleUser.AssumedRoleId,
	}, nil
}

func (s *Service) GetAssumedRoleCredentials(ctx context.Context, params *RoleParams) (map[string]interface{}, error) {
	role, err := s.getAssumedRole(ctx, params)
	if err != nil {
		return nil, err
	}
	creds := role.Credentials
	expiration := *creds.Expiration
	updated := expiration.Add(-60 * time.Minute)
	return map[string]interface{}{
		"Code":            "Success",
		"LastUpdated":     updated.UTC().Format("2006-01-02T15:04:05Z"),
		"Type":            "AWS-HMAC",
		"AccessKeyId":     *creds.AccessKeyId,
		"SecretAccessKey": *creds.SecretAccessKey,
		"Token":           *creds.SessionToken,
		"Expiration":      expiration.UTC().Format("2006-01-02T15:04:05Z"),
	}, nil
}

func (s *Service) getRoleARN(ctx context.Context, params *RoleParams) (string, error) {
	accountID := params.AccountID
	if accountID != "" {
		if mapped, ok := s.cfg.AWSAccountMap[accountID]; ok {
			accountID = mapped
		}
	} else {
		if s.cfg.DefaultAccountID != "" {
			accountID = s.cfg.DefaultAccountID
		} else {
			var roleName string
			if strings.Contains(params.Name, "/") {
				idx := strings.LastIndex(params.Name, "/")
				roleName = params.Name[idx+1:]
			} else {
				roleName = params.Name
			}
			result, err := s.iamClient.GetRole(ctx, &iam.GetRoleInput{
				RoleName: aws.String(roleName),
			})
			if err != nil {
				return "", fmt.Errorf("getting role: %w", err)
			}
			return *result.Role.Arn, nil
		}
	}
	return fmt.Sprintf("arn:aws:iam::%s:role/%s", accountID, params.Name), nil
}

func (s *Service) getAssumedRole(ctx context.Context, params *RoleParams) (*sts.AssumeRoleOutput, error) {
	arn, err := s.getRoleARN(ctx, params)
	if err != nil {
		return nil, err
	}

	s.roleCacheMu.RLock()
	cached, ok := s.roleCache[arn]
	s.roleCacheMu.RUnlock()

	if ok {
		threshold := time.Duration(s.cfg.RoleExpirationThreshold) * time.Minute
		if time.Now().Add(threshold).Before(cached.expiry) {
			return cached.result, nil
		}
	}

	sessionName := params.SessionName
	if sessionName == "" {
		sessionName = "devproxyauth"
	}

	input := &sts.AssumeRoleInput{
		RoleArn:         aws.String(arn),
		RoleSessionName: aws.String(sessionName),
	}
	if params.ExternalID != "" {
		input.ExternalId = aws.String(params.ExternalID)
	}

	result, err := s.stsClient.AssumeRole(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("assuming role %s: %w", arn, err)
	}

	s.roleCacheMu.Lock()
	s.roleCache[arn] = &cachedRole{
		result: result,
		expiry: *result.Credentials.Expiration,
	}
	s.roleCacheMu.Unlock()

	return result, nil
}

func (s *Service) findContainer(ctx context.Context, ip string) (*docker.ContainerJSON, error) {
	s.containerMu.RLock()
	cachedID, ok := s.containerMapping[ip]
	s.containerMu.RUnlock()

	if ok {
		ctr, err := s.docker.ContainerInspect(ctx, cachedID)
		if err == nil && ctr.State.Running {
			return ctr, nil
		}
		s.containerMu.Lock()
		delete(s.containerMapping, ip)
		s.containerMu.Unlock()
	}

	var fqdn string
	if s.cfg.RoleReverseLookup {
		names, err := net.LookupAddr(ip)
		if err == nil && len(names) > 0 {
			fqdn = names[0]
		}
	}

	containers, err := s.docker.ContainerList(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}

	pattern := regexp.MustCompile(s.cfg.HostnameMatchRegex)

	for _, c := range containers {
		ctr, err := s.docker.ContainerInspect(ctx, c.ID)
		if err != nil {
			slog.Error("inspecting container", "id", c.ID, "error", err)
			continue
		}

		if ctr.NetworkSettings.IPAddress == ip {
			s.cacheContainer(ip, c.ID)
			return ctr, nil
		}

		for _, netCfg := range ctr.NetworkSettings.Networks {
			if netCfg.IPAddress == ip {
				s.cacheContainer(ip, c.ID)
				return ctr, nil
			}
		}

		if s.cfg.RoleReverseLookup && fqdn != "" {
			hostname := ctr.Config.Hostname
			domain := ctr.Config.Domainname
			containerFQDN := fmt.Sprintf("%s.%s", hostname, domain)
			fqdnGroups := pattern.FindStringSubmatch(fqdn)
			ctrGroups := pattern.FindStringSubmatch(containerFQDN)
			if len(fqdnGroups) > 1 && len(ctrGroups) > 1 && fqdnGroups[1] == ctrGroups[1] {
				s.cacheContainer(ip, c.ID)
				return ctr, nil
			}
		}
	}

	slog.Error("no container found", "ip", ip)
	return nil, nil
}

func (s *Service) cacheContainer(ip, id string) {
	s.containerMu.Lock()
	s.containerMapping[ip] = id
	s.containerMu.Unlock()
}

func splitEnvVar(envvar string) (string, string) {
	parts := strings.SplitN(envvar, "=", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return parts[0], ""
}

var ErrUnexpectedRole = fmt.Errorf("requested role does not match container role")
