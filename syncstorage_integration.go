package tms

import "sync"

var syncStorageCompletedOnce sync.Once

// onRunningStarted notifies sync-storage that test execution has started.
func onRunningStarted() {
	if syncStorageRunner == nil || !syncStorageRunner.IsRunning() {
		return
	}
	syncStorageRunner.SetWorkerStatus("in_progress")
}

// onBlockCompleted notifies sync-storage that the worker finished (once per process).
// Does not wait for Work X — that belongs in completeSyncStorage (Flush / Run teardown).
func onBlockCompleted() {
	if syncStorageRunner == nil || !syncStorageRunner.IsRunning() {
		return
	}
	syncStorageCompletedOnce.Do(func() {
		syncStorageRunner.SetWorkerStatus("completed")
	})
}

// completeSyncStorage awaits Work X after the worker completed. Safe to call multiple times.
func completeSyncStorage() {
	onBlockCompleted()
	if syncStorageRunner == nil {
		return
	}
	syncStorageRunner.CompleteProcessing()
}
