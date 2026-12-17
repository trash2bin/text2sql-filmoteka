package query

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trash2bin/agentygo/core"
)

// Ядро отдаёт бюджет и код предупреждения структурными полями: поток и журнал
// обязаны донести их до интерфейса, а не оставить один текст.
func TestEventFromKeepsTypedFields(t *testing.T) {
	event := eventFrom(core.Event{
		Kind:        core.EventBudget,
		Text:        "Turn limit is almost exhausted.",
		Budget:      &core.BudgetEvent{Resource: core.ResourceTurns, Limit: 4, Used: 4},
		WarningCode: core.WarningReplyNotWaiting,
		Interaction: &core.Interaction{Kind: core.InteractionKindQuestion, Title: "Уточнение"},
	})
	if event.Budget == nil || event.Budget.Resource != core.ResourceTurns ||
		event.Budget.Limit != 4 || event.Budget.Used != 4 {
		t.Fatalf("бюджет потерян: %+v", event.Budget)
	}
	if event.WarningCode != string(core.WarningReplyNotWaiting) {
		t.Fatalf("код предупреждения = %q", event.WarningCode)
	}
	if event.Interaction == nil || event.Interaction.Kind != core.InteractionKindQuestion {
		t.Fatalf("вид запроса потерян: %+v", event.Interaction)
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{
		`"budget":{"resource":"turns","limit":4,"used":4}`,
		`"warning_code":"reply_not_waiting"`,
		`"kind":"question"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("в кадре нет %s: %s", want, raw)
		}
	}
}
