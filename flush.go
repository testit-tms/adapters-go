package tms

import (
	"sync"
	"testing"

	"golang.org/x/exp/slog"
)

var (
	// pendingResults stores test results when importRealtime is false.
	// Pointers are used so that mutations (e.g. AfterTest adding teardowns)
	// after buffering are reflected at flush time.
	pendingResults   []*TestResult
	pendingResultsMu sync.Mutex

	// flushOnce ensures flush is only executed once.
	flushOnce sync.Once
)

// Run is the recommended way to use the adapter with importRealtime=false.
// Call it from TestMain to guarantee all buffered results are flushed:
//
//	func TestMain(m *testing.M) {
//	    os.Exit(tms.Run(m))
//	}
func Run(m *testing.M) int {
	code := m.Run()
	if !cfg.ImportRealtime {
		Flush()
	} else {
		// Realtime already wrote results; still need worker completed + wait-completion.
		completeSyncStorage()
	}
	return code
}

// Flush writes all pending test results to TMS and notifies sync-storage.
// With importRealtime=false, call it from TestMain via Run after m.Run():
//
//	func TestMain(m *testing.M) {
//	    os.Exit(tms.Run(m))
//	}
func Flush() {
	flushOnce.Do(doFlush)
}

func doFlush() {
	const op = "tms.doFlush"

	pendingResultsMu.Lock()
	results := make([]*TestResult, len(pendingResults))
	copy(results, pendingResults)
	pendingResults = nil
	pendingResultsMu.Unlock()

	if len(results) == 0 {
		logger.Info("No pending test results to flush", slog.String("op", op))
		completeSyncStorage()
		return
	}

	logger.Info("Flushing pending test results",
		slog.Int("count", len(results)),
		slog.String("op", op))

	tests := make([]TestResult, 0, len(results))
	for _, tr := range results {
		tests = append(tests, *tr)
	}

	idsByExternalID, err := client.writeTests(tests)
	if err != nil {
		logger.Error("error writing pending test results in batch",
			"error", err,
			slog.String("op", op))
	}

	for _, tr := range results {
		id := idsByExternalID[tr.externalId]
		if id == "" {
			continue
		}
		if tpo, ok := testPhaseObjects[tr.externalKey]; ok {
			tpo.resultID = id
		}
	}

	logger.Info("Flush completed", slog.Int("count", len(results)), slog.String("op", op))

	// Notify sync-storage that all tests are done, then await Work X.
	completeSyncStorage()
}

// addPendingResult adds a test result to the pending buffer.
// A pointer is stored so that later mutations (e.g. teardowns added
// by AfterTest) are visible when Flush() reads the results.
func addPendingResult(tr *TestResult) {
	pendingResultsMu.Lock()
	pendingResults = append(pendingResults, tr)
	pendingResultsMu.Unlock()
}
