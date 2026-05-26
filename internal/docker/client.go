package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

type Client struct {
	httpClient *http.Client
	host       string
	scheme     string
}

func NewClient(dockerURL string) (*Client, error) {
	c := &Client{}

	if strings.HasPrefix(dockerURL, "unix://") {
		socketPath := strings.TrimPrefix(dockerURL, "unix://")
		c.scheme = "http"
		c.host = "localhost"
		c.httpClient = &http.Client{
			Transport: &http.Transport{
				DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
					return net.Dial("unix", socketPath)
				},
			},
		}
	} else {
		u, err := url.Parse(dockerURL)
		if err != nil {
			return nil, fmt.Errorf("parsing docker URL: %w", err)
		}
		c.scheme = u.Scheme
		c.host = u.Host
		c.httpClient = &http.Client{}
	}

	return c, nil
}

type Container struct {
	ID string `json:"Id"`
}

type ContainerJSON struct {
	ID              string           `json:"Id"`
	State           *ContainerState  `json:"State"`
	Config          *ContainerConfig `json:"Config"`
	NetworkSettings *NetworkSettings `json:"NetworkSettings"`
}

type ContainerState struct {
	Running bool `json:"Running"`
}

type ContainerConfig struct {
	Hostname   string            `json:"Hostname"`
	Domainname string            `json:"Domainname"`
	Env        []string          `json:"Env"`
	Labels     map[string]string `json:"Labels"`
}

type NetworkSettings struct {
	IPAddress string                    `json:"IPAddress"`
	Networks  map[string]*NetworkConfig `json:"Networks"`
}

type NetworkConfig struct {
	IPAddress string `json:"IPAddress"`
}

func (c *Client) ContainerList(ctx context.Context) ([]Container, error) {
	resp, err := c.get(ctx, "/containers/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("docker API error (status %d): %s", resp.StatusCode, body)
	}

	var containers []Container
	if err := json.NewDecoder(resp.Body).Decode(&containers); err != nil {
		return nil, fmt.Errorf("decoding container list: %w", err)
	}
	return containers, nil
}

func (c *Client) ContainerInspect(ctx context.Context, id string) (*ContainerJSON, error) {
	resp, err := c.get(ctx, "/containers/"+id+"/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("docker API error (status %d): %s", resp.StatusCode, body)
	}

	var ctr ContainerJSON
	if err := json.NewDecoder(resp.Body).Decode(&ctr); err != nil {
		return nil, fmt.Errorf("decoding container inspect: %w", err)
	}
	return &ctr, nil
}

func (c *Client) get(ctx context.Context, path string) (*http.Response, error) {
	u := fmt.Sprintf("%s://%s/v1.43%s", c.scheme, c.host, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	return c.httpClient.Do(req)
}

var ErrNotFound = fmt.Errorf("not found")
