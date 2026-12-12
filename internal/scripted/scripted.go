// Пакет scripted подставляет заранее записанное поведение модели: прогон без
// ключа и без сети. Это не путь вопроса, а замена клиента провайдера.
package scripted

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"
)

// Заранее заданное поведение модели: те же структуры, что вернул бы провайдер,
// записанные в файл.
type Script struct {
	Responses []llm.Response      `json:"responses"`
	Events    [][]llm.StreamEvent `json:"events,omitempty"`
}

// Читает поведение из файла. Номера вызовов тулов обязаны быть заполнены:
// по ним ядро сопоставляет результаты с вызовами.
func Load(path string) (Script, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Script{}, fmt.Errorf("scripted: read script: %w", err)
	}
	var script Script
	if err := json.Unmarshal(data, &script); err != nil {
		return Script{}, fmt.Errorf("scripted: decode script: %w", err)
	}
	if len(script.Responses) == 0 {
		return Script{}, errors.New("scripted: script has no responses")
	}
	for index := range script.Responses {
		parts := script.Responses[index].Message.Parts
		for partIndex := range parts {
			call := parts[partIndex].ToolCall
			if call == nil {
				continue
			}
			if call.ID == "" || call.Name == "" {
				return Script{}, fmt.Errorf("scripted: response %d has a tool call without id or name", index+1)
			}
			if len(call.Arguments) == 0 {
				call.Arguments = json.RawMessage(`{}`)
			}
		}
	}
	return script, nil
}

// Поведение из одного SQL: модель зовёт тул и завершает сессию.
func SQLScript(sql string) Script {
	arguments, _ := json.Marshal(map[string]string{"sql": sql})
	return Script{Responses: []llm.Response{
		{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
			Kind:     "tool_call",
			ToolCall: &core.ToolCall{ID: "scripted-1", Name: "run_read_query", Arguments: arguments},
		}}}},
		{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
			Kind: "text",
			Text: "готово",
		}}}},
	}}
}

// Выдаёт скрипт заново каждой новой сессии: демо-сервер обслуживает много
// вопросов одним поведением, а клиент ядра расходует ответы по одному. Клиент
// держится на сессию, иначе два одновременных вопроса сбрасывали бы друг друга.
type Player struct {
	script  Script
	mu      sync.Mutex
	clients map[string]*llm.ScriptedClient
}

func NewPlayer(script Script) *Player {
	return &Player{script: script, clients: map[string]*llm.ScriptedClient{}}
}

func (p *Player) Stream(ctx context.Context, request llm.Request, emit func(llm.StreamEvent) error) (llm.Response, error) {
	p.mu.Lock()
	client, ok := p.clients[request.SessionID]
	if !ok {
		client = &llm.ScriptedClient{Responses: p.script.Responses, Events: p.script.Events}
		p.clients[request.SessionID] = client
	}
	p.mu.Unlock()
	return client.Stream(ctx, request, emit)
}
