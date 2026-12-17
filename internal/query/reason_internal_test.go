package query

import (
	"testing"

	"github.com/trash2bin/agentygo/core"
)

func TestStoppedText(t *testing.T) {
	cases := []struct {
		name   string
		result core.SessionResult
		want   string
	}{
		{"успех", core.SessionResult{Status: core.StatusSucceeded, Reason: core.StopReasonCompleted}, ""},
		{"бюджет", core.SessionResult{Status: core.StatusFailed, Reason: core.StopReasonBudget}, "budget exhausted"},
		{"модель", core.SessionResult{Status: core.StatusFailed, Reason: core.StopReasonLLMError}, "model did not answer"},
		{"отмена", core.SessionResult{Status: core.StatusCancelled, Reason: core.StopReasonCancelled}, "session cancelled"},
		{"хранилище", core.SessionResult{Status: core.StatusFailed, Reason: core.StopReasonStorageError}, "session storage failed"},
		{"внутренняя", core.SessionResult{Status: core.StatusFailed, Reason: core.StopReasonInternalError}, "session failed"},
		{"замещена", core.SessionResult{Status: core.StatusSuperseded}, "session superseded"},
		{"истекла", core.SessionResult{Status: core.StatusExpired}, "session expired"},
		{"без причины", core.SessionResult{Status: core.StatusFailed}, "session failed"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := stoppedText(test.result); got != test.want {
				t.Fatalf("stoppedText = %q, want %q", got, test.want)
			}
		})
	}
}
