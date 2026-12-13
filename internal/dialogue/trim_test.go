package dialogue

import (
	"strings"
	"testing"

	"github.com/trash2bin/agentygo/core"
)

func text(value string) core.Message {
	return core.Message{Role: core.RoleUser, Parts: []core.Part{{Kind: "text", Text: value}}}
}

func TestTrimKeepsTailWithinLimit(t *testing.T) {
	history := []core.Message{text("первое"), text("второе"), text("третье")}
	kept := trim(history, messageSize(history[2])+1)
	if len(kept) != 1 || kept[0].Parts[0].Text != "третье" {
		t.Fatalf("kept = %d messages, want the last one", len(kept))
	}
}

func TestTrimKeepsAllWhenShort(t *testing.T) {
	history := []core.Message{text("раз"), text("два")}
	if kept := trim(history, 1<<20); len(kept) != 2 {
		t.Fatalf("kept = %d messages, want both", len(kept))
	}
}

func TestLastMessageSurvivesTrim(t *testing.T) {
	history := []core.Message{text("старое"), text(strings.Repeat("я", 100))}
	if kept := trim(history, 8); len(kept) != 1 || len(kept[0].Parts[0].Text) != len(strings.Repeat("я", 100)) {
		t.Fatalf("kept = %+v, want the oversized last message", kept)
	}
}
