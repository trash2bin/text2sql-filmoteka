package querytool

import (
	"context"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/exec"
)

// inspect сверяет план с набором отношений витрины и с потолком стоимости. Пустые
// строки означают, что запрос можно исполнять; иначе это слой и причина отказа.
// Ошибка плана относится к СУБД: отклонила она, а не проверка дерева.
func (p *Provider) inspect(ctx context.Context, canonical string) (string, string) {
	plan, err := p.runner.Explain(ctx, p.userID, canonical)
	if err != nil {
		return audit.LayerDatabase, "query plan is not available: " + exec.Reason(ctx, err)
	}
	// имя отношения не называется: модели оно ничего не даёт, а каталог в причине
	// отказа это данные, которых там быть не должно
	if relation, ok := outsideBase(p.base, plan); ok {
		// модели имя не нужно, а разбирать ложное срабатывание без него нечем
		p.logger.Warn("query plan reads a relation outside the api views", "relation", relation)
		return audit.LayerValidator, "relation outside the api views"
	}
	if plan.Cost > p.maxCost {
		return audit.LayerValidator, "query cost is above the limit"
	}
	return "", ""
}

// outsideBase ищет отношение плана, до которого не разворачивается ни одно
// представление api: второй проход по тому же вопросу, независимый от проверки дерева.
func outsideBase(base map[string]bool, plan exec.Plan) (string, bool) {
	for _, relation := range plan.Relations {
		name := relation.Schema + "." + relation.Name
		if !base[name] {
			return name, true
		}
	}
	return "", false
}
