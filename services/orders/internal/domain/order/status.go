// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package order

type Status string

const (
	StatusPending          Status = "pending"
	StatusQueued           Status = "queued"
	StatusProcessing       Status = "processing"
	StatusCompleted        Status = "completed"
	StatusCancelled        Status = "cancelled"
	StatusQueuingFailed    Status = "queuing_failed"
	StatusProcessingFailed Status = "processing_failed"
	StatusUndetermined     Status = "undetermined"
)

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusQueued, StatusProcessing, StatusCompleted, StatusCancelled,
		StatusQueuingFailed, StatusProcessingFailed, StatusUndetermined:
		return true
	default:
		return false
	}
}
