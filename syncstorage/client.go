package syncstorage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is a simple HTTP client for the Sync Storage service.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new Sync Storage client.
func NewClient(port string) *Client {
	return &Client{
		baseURL: fmt.Sprintf("http://localhost:%s", port),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// SetPort rebinds the client to a new localhost port.
func (c *Client) SetPort(port string) {
	c.baseURL = fmt.Sprintf("http://localhost:%s", port)
}

// RegisterRequest represents a worker registration request.
type RegisterRequest struct {
	PID       string `json:"pid"`
	TestRunID string `json:"testRunId"`
}

// RegisterResponse represents a worker registration response.
type RegisterResponse struct {
	IsMaster bool `json:"is_master"`
}

// SetWorkerStatusRequest represents a request to set worker status.
type SetWorkerStatusRequest struct {
	PID       string `json:"pid"`
	Status    string `json:"status"`
	TestRunID string `json:"testRunId"`
}

// TestResultCutModel represents a cut-down test result for sync storage.
type TestResultCutModel struct {
	ProjectID          string `json:"projectId"`
	AutoTestExternalID string `json:"autoTestExternalId"`
	StatusCode         string `json:"statusCode"`
	StatusType         string `json:"statusType"`
	StartedOn          string `json:"startedOn"`
}

type healthResponse struct {
	Status    string `json:"status"`
	TestRunID string `json:"testRunId"`
}

// HealthCheck checks if the sync storage service is running.
func (c *Client) HealthCheck() error {
	resp, err := c.httpClient.Get(c.baseURL + "/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check failed with status %d", resp.StatusCode)
	}
	return nil
}

// FetchHealthTestRunID reads /health.testRunId (empty if missing/legacy).
func (c *Client) FetchHealthTestRunID() (string, error) {
	resp, err := c.httpClient.Get(c.baseURL + "/health")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("health check failed with status %d", resp.StatusCode)
	}
	var h healthResponse
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return "", err
	}
	return h.TestRunID, nil
}

// Register registers a worker with the sync storage service.
func (c *Client) Register(req RegisterRequest) (*RegisterResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal register request: %w", err)
	}
	resp, err := c.httpClient.Post(c.baseURL+"/register", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to register worker: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("register failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	var result RegisterResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode register response: %w", err)
	}
	return &result, nil
}

// SetWorkerStatus sets the status of a worker.
func (c *Client) SetWorkerStatus(req SetWorkerStatusRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal set worker status request: %w", err)
	}
	resp, err := c.httpClient.Post(c.baseURL+"/set_worker_status", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to set worker status: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("set worker status failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// KeepAliveDetailed posts keep-alive. workerNotFound is true only for 404 + "Worker not found".
func (c *Client) KeepAliveDetailed(pid, testRunID string) (workerNotFound bool, status int, err error) {
	payload, _ := json.Marshal(map[string]string{"pid": pid, "testRunId": testRunID})
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(c.baseURL+"/keep_alive", "application/json", bytes.NewReader(payload))
	if err != nil {
		return false, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusNotFound && strings.Contains(string(body), "Worker not found") {
		return true, resp.StatusCode, nil
	}
	return false, resp.StatusCode, nil
}

// WaitCompletion waits for Work X to finish.
func (c *Client) WaitCompletion(testRunID string) error {
	client := &http.Client{Timeout: 120 * time.Second}
	url := fmt.Sprintf("%s/wait-completion?testRunId=%s", c.baseURL, testRunID)
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("wait-completion failed with status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// ForceCompletion forces Work X completion as a fallback.
func (c *Client) ForceCompletion(testRunID string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	url := fmt.Sprintf("%s/force-completion?testRunId=%s", c.baseURL, testRunID)
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("force-completion failed with status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// SendInProgressTestResult sends an in-progress test result to sync storage.
func (c *Client) SendInProgressTestResult(testRunID string, model TestResultCutModel) error {
	body, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("failed to marshal test result: %w", err)
	}
	url := fmt.Sprintf("%s/in_progress_test_result?testRunId=%s", c.baseURL, testRunID)
	resp, err := c.httpClient.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to send in-progress test result: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("send in-progress test result failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}
