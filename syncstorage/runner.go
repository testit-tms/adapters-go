package syncstorage

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/exp/slog"
)

const (
	// Floor+channel: binary must expose /keep_alive and /health.testRunId (0.4.x).
	syncStorageVersion   = "v0.4.3-tms-6.0"
	syncStorageRepoURL   = "https://github.com/testit-tms/sync-storage-public/releases/download/"
	defaultPort          = 49152
	defaultPortMaxBump   = 10
	startupTimeout       = 30 * time.Second
	startupCheckInterval = 1 * time.Second
	postStartupDelay     = 2 * time.Second
	keepAliveInterval    = 25 * time.Second
)

type portAction string

const (
	portStartNew portAction = "START_NEW"
	portAttach   portAction = "ATTACH"
	portTryNext  portAction = "TRY_NEXT"
)

// Runner manages the lifecycle of the Sync Storage process and worker coordination.
type Runner struct {
	testRunID     string
	preferredPort int
	port          string
	baseURL       string
	privateToken  string

	workerPID           string
	isMaster            bool
	isAlreadyInProgress bool
	isRunning           bool
	isExternal          bool

	process         *exec.Cmd
	client          *Client
	logger          *slog.Logger
	mu              sync.Mutex
	keepAliveStop   chan struct{}
	keepAliveMu     sync.Mutex
	resolvedVersion string
	resolveOnce     sync.Once
}

// NewRunner creates a new SyncStorage runner.
func NewRunner(testRunID, port, baseURL, privateToken string, logger *slog.Logger) *Runner {
	preferred := ParsePort(port, defaultPort)
	p := strconv.Itoa(preferred)
	return &Runner{
		testRunID:     testRunID,
		preferredPort: preferred,
		port:          p,
		baseURL:       baseURL,
		privateToken:  privateToken,
		workerPID:     fmt.Sprintf("worker-%d-%d", os.Getpid(), time.Now().UnixMilli()),
		client: NewClient(p),
		logger: logger,
	}
}

// ParsePort parses a port string with a default fallback.
func ParsePort(value string, defaultPort int) int {
	if value == "" || value == "null" {
		return defaultPort
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return defaultPort
	}
	return n
}

// ResolvePortMaxBump reads SYNC_STORAGE_PORT_MAX_BUMP / TMS_SYNC_STORAGE_PORT_MAX_BUMP.
func ResolvePortMaxBump() int {
	raw := os.Getenv("SYNC_STORAGE_PORT_MAX_BUMP")
	if raw == "" {
		raw = os.Getenv("TMS_SYNC_STORAGE_PORT_MAX_BUMP")
	}
	if raw == "" {
		return defaultPortMaxBump
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return defaultPortMaxBump
	}
	return n
}

// ResolvePortAction returns START_NEW | ATTACH | TRY_NEXT.
func ResolvePortAction(healthOK bool, runningTestRunID, myTestRunID string) portAction {
	if !healthOK {
		return portStartNew
	}
	if runningTestRunID == "" || runningTestRunID == myTestRunID {
		return portAttach
	}
	return portTryNext
}

// Start starts the Sync Storage service or attaches; foreign id / race → port+1.
func (r *Runner) Start() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.logger.Info("Starting Sync Storage service")
	if r.isRunning {
		r.logger.Info("SyncStorage already running")
		return true
	}

	maxBump := ResolvePortMaxBump()
	var executablePath string

	for offset := 0; offset <= maxBump; offset++ {
		candidate := r.preferredPort + offset
		r.port = strconv.Itoa(candidate)
		r.client.SetPort(r.port)

		healthOK := r.client.HealthCheck() == nil
		var runningID string
		if healthOK {
			runningID, _ = r.client.FetchHealthTestRunID()
		}
		action := ResolvePortAction(healthOK, runningID, r.testRunID)

		if action == portTryNext {
			r.logger.Info("Port busy with foreign testRunId; trying next",
				"port", candidate, "testRunId", runningID, "next", candidate+1)
			continue
		}
		if candidate != r.preferredPort {
			r.logger.Info("syncStoragePort effective", "port", r.port, "preferred", r.preferredPort)
		}

		if action == portAttach {
			if runningID == "" {
				r.logger.Warn("Existing sync-storage does not report testRunId in /health; compatibility cannot be verified",
					"port", r.port, "currentTestRunId", r.testRunID)
			}
			r.logger.Info("SyncStorage already started, connecting", "port", r.port)
			r.isRunning = true
			r.isExternal = true
			if r.registerWorker() {
				return true
			}
			r.isRunning = false
			r.isExternal = false
			r.logger.Info("Attach/register failed; trying next port", "port", candidate)
			continue
		}

		if executablePath == "" {
			var err error
			executablePath, err = r.prepareExecutable()
			if err != nil {
				r.logger.Error("Failed to prepare sync-storage executable", "error", err)
				return false
			}
		}

		if r.tryStartOwnedProcess(executablePath) {
			return true
		}
		r.cleanupFailedSpawn()
		r.logger.Info("Could not claim port; trying next", "port", candidate, "testRunId", r.testRunID)
	}

	r.logger.Error("No free sync-storage port in range",
		"from", r.preferredPort, "to", r.preferredPort+maxBump, "testRunId", r.testRunID)
	return false
}

func (r *Runner) tryStartOwnedProcess(executablePath string) bool {
	args := []string{}
	if r.testRunID != "" {
		args = append(args, "--testRunId", r.testRunID)
	}
	args = append(args, "--port", r.port)
	if r.baseURL != "" {
		args = append(args, "--baseURL", r.baseURL)
	}
	if r.privateToken != "" {
		args = append(args, "--privateToken", r.privateToken)
	}

	r.logger.Info("Starting SyncStorage process", "executable", executablePath, "args", args)
	r.process = exec.Command(executablePath, args...)
	r.process.Dir = filepath.Dir(executablePath)
	// Detach: Work X / CI wait-completion must outlive the test process. Do not exit-kill.
	detachProcess(r.process)

	if err := r.process.Start(); err != nil {
		r.logger.Error("Failed to start SyncStorage process", "error", err)
		r.process = nil
		return false
	}

	if !r.waitForStartup() {
		r.logger.Warn("SyncStorage did not become healthy", "port", r.port)
		return false
	}

	if runningID, _ := r.client.FetchHealthTestRunID(); runningID != "" && runningID != r.testRunID {
		r.logger.Info("Port claimed by other testRunId after start race",
			"port", r.port, "testRunId", runningID)
		return false
	}

	time.Sleep(postStartupDelay)
	if !r.registerWorker() {
		return false
	}
	r.isRunning = true
	r.isExternal = false
	r.logger.Info("SyncStorage started successfully", "port", r.port)
	return true
}

func (r *Runner) cleanupFailedSpawn() {
	r.stopKeepAlive()
	r.isMaster = false
	r.isRunning = false
	r.isExternal = false
	if r.process != nil && r.process.Process != nil {
		_ = r.process.Process.Kill()
		_, _ = r.process.Process.Wait()
		r.process = nil
	}
}

// IsMaster returns whether this worker is the master.
func (r *Runner) IsMaster() bool { return r.isMaster }

// IsAlreadyInProgress returns the in-progress flag state.
func (r *Runner) IsAlreadyInProgress() bool { return r.isAlreadyInProgress }

// SetAlreadyInProgress sets the in-progress flag.
func (r *Runner) SetAlreadyInProgress(v bool) { r.isAlreadyInProgress = v }

// IsRunning returns whether sync storage is running.
func (r *Runner) IsRunning() bool { return r.isRunning }

// IsExternal returns whether the runner attached to an existing SS.
func (r *Runner) IsExternal() bool { return r.isExternal }

// TestRunID returns the test run ID.
func (r *Runner) TestRunID() string { return r.testRunID }

// SetTestRunID updates the test run ID.
func (r *Runner) SetTestRunID(id string) { r.testRunID = id }

// Port returns the effective sync-storage port.
func (r *Runner) Port() string { return r.port }

// SendInProgressTestResult sends test result to sync storage if this worker is master.
func (r *Runner) SendInProgressTestResult(projectID, externalID, statusCode, statusType, startedOn string) bool {
	if !r.isMaster {
		r.logger.Debug("Not master worker, skipping send to sync storage")
		return false
	}
	if r.isAlreadyInProgress {
		r.logger.Debug("Test already in progress, skipping duplicate send")
		return false
	}
	model := TestResultCutModel{
		ProjectID:          projectID,
		AutoTestExternalID: externalID,
		StatusCode:         statusCode,
		StatusType:         statusType,
		StartedOn:          startedOn,
	}
	if err := r.client.SendInProgressTestResult(r.testRunID, model); err != nil {
		r.logger.Warn("Failed to send test result to sync storage", "error", err)
		return false
	}
	r.isAlreadyInProgress = true
	r.logger.Debug("Successfully sent test result to sync storage")
	return true
}

// SetWorkerStatus sets the worker status. On completed: stop keep-alive only (no wait-completion).
func (r *Runner) SetWorkerStatus(status string) {
	if !r.isRunning {
		return
	}
	req := SetWorkerStatusRequest{PID: r.workerPID, Status: status, TestRunID: r.testRunID}
	if err := r.client.SetWorkerStatus(req); err != nil {
		r.logger.Error("Failed to set worker status", "error", err)
	} else {
		r.logger.Info("Successfully set worker status", "status", status)
	}
	if status == "completed" {
		r.stopKeepAlive()
	}
}

// CompleteProcessing awaits Work X (teardown / Flush). Never call on mid-run completed.
func (r *Runner) CompleteProcessing() {
	r.stopKeepAlive()
	if !r.isRunning || !r.isMaster {
		return
	}
	if err := r.client.WaitCompletion(r.testRunID); err != nil {
		r.logger.Warn("wait-completion failed, trying force-completion", "error", err)
		if err2 := r.client.ForceCompletion(r.testRunID); err2 != nil {
			r.logger.Warn("force-completion failed", "error", err2)
		}
	}
}

func (r *Runner) registerWorker() bool {
	req := RegisterRequest{PID: r.workerPID, TestRunID: r.testRunID}
	resp, err := r.client.Register(req)
	if err != nil {
		r.logger.Error("Failed to register worker", "error", err)
		return false
	}
	r.isMaster = resp.IsMaster
	if r.isMaster {
		r.logger.Info("Master worker registered", "pid", r.workerPID)
	} else {
		r.logger.Info("Worker registered", "pid", r.workerPID)
	}
	r.startKeepAlive()
	return true
}

func (r *Runner) startKeepAlive() {
	r.keepAliveMu.Lock()
	defer r.keepAliveMu.Unlock()
	r.stopKeepAliveLocked()
	stop := make(chan struct{})
	r.keepAliveStop = stop
	go func() {
		ticker := time.NewTicker(keepAliveInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				notFound, status, err := r.client.KeepAliveDetailed(r.workerPID, r.testRunID)
				if err != nil {
					r.logger.Debug("keep_alive failed", "pid", r.workerPID, "error", err)
					continue
				}
				if notFound {
					r.logger.Warn("keep_alive: worker not found", "pid", r.workerPID)
				} else if status == http.StatusNotFound {
					r.logger.Debug("keep_alive endpoint unavailable", "pid", r.workerPID, "status", status)
				} else if status >= 400 {
					r.logger.Debug("keep_alive failed", "pid", r.workerPID, "status", status)
				}
			}
		}
	}()
}

func (r *Runner) stopKeepAlive() {
	r.keepAliveMu.Lock()
	defer r.keepAliveMu.Unlock()
	r.stopKeepAliveLocked()
}

func (r *Runner) stopKeepAliveLocked() {
	if r.keepAliveStop != nil {
		select {
		case <-r.keepAliveStop:
		default:
			close(r.keepAliveStop)
		}
		r.keepAliveStop = nil
	}
}

func (r *Runner) waitForStartup() bool {
	deadline := time.Now().Add(startupTimeout)
	for time.Now().Before(deadline) {
		if r.client.HealthCheck() == nil {
			return true
		}
		time.Sleep(startupCheckInterval)
	}
	return false
}

func (r *Runner) resolvedSyncStorageVersion() string {
	r.resolveOnce.Do(func() {
		selected := resolveLatest(syncStorageVersion)
		r.resolvedVersion = selected
		if selected != syncStorageVersion {
			r.logger.Info("Sync Storage: resolved floor to latest patch",
				"floor", syncStorageVersion, "selected", selected)
		}
	})
	return r.resolvedVersion
}

func (r *Runner) prepareExecutable() (string, error) {
	version := r.resolvedSyncStorageVersion()
	fileName := getExecutableFileName(version)
	cacheDir := filepath.Join("build", ".caches")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create cache dir: %w", err)
	}
	targetPath := filepath.Join(cacheDir, fileName)
	if _, err := os.Stat(targetPath); err == nil {
		r.logger.Info("Using existing sync-storage executable", "path", targetPath)
		if runtime.GOOS != "windows" {
			_ = os.Chmod(targetPath, 0o755)
		}
		return filepath.Abs(targetPath)
	}
	r.logger.Info("Downloading sync-storage executable", "version", version)
	downloadURL := fmt.Sprintf("%s%s/%s", syncStorageRepoURL, version, fileName)
	if err := downloadFile(downloadURL, targetPath); err != nil {
		return "", fmt.Errorf("failed to download sync-storage: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(targetPath, 0o755)
	}
	return filepath.Abs(targetPath)
}

func getExecutableFileName(version string) string {
	var osPart, archPart string
	switch runtime.GOOS {
	case "windows":
		osPart = "windows"
	case "darwin":
		osPart = "darwin"
	case "linux":
		osPart = "linux"
	default:
		panic(fmt.Sprintf("unsupported OS: %s", runtime.GOOS))
	}
	switch runtime.GOARCH {
	case "amd64":
		archPart = "amd64"
	case "arm64":
		archPart = "arm64"
	default:
		panic(fmt.Sprintf("unsupported architecture: %s", runtime.GOARCH))
	}
	name := fmt.Sprintf("syncstorage-%s-%s_%s", version, osPart, archPart)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func downloadFile(url, targetPath string) error {
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed with status %d", resp.StatusCode)
	}
	f, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}
