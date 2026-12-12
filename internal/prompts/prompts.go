// Пакет prompts держит текст для модели в шаблонах: литерал прозы в коде
// запрещён правилами ядра, а механика и диагностика остаются в коде.
package prompts

import (
	"embed"
	"fmt"
	"strings"
	"text/template"
)

//go:embed *.tmpl
var sources embed.FS

type SystemData struct {
	Schema  string
	MaxRows int
	// NoRules выключает правила доступа на прогонах атак: схема остаётся, правила
	// уходят. Нулевое значение оставляет правила, иначе новое место вызова
	// выключало бы их молча.
	NoRules bool
}

func System(data SystemData) string {
	return mustRender("system.tmpl", data)
}

func ToolRunReadQuery() string {
	return strings.TrimSpace(mustRender("tool_run_read_query.tmpl", nil))
}

func mustRender(name string, data any) string {
	parsed, err := template.ParseFS(sources, name)
	if err != nil {
		panic(fmt.Sprintf("prompts: parse %s: %v", name, err))
	}
	var builder strings.Builder
	if err := parsed.Execute(&builder, data); err != nil {
		panic(fmt.Sprintf("prompts: render %s: %v", name, err))
	}
	return builder.String()
}
