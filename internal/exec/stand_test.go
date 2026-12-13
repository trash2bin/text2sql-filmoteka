package exec_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/config"
	"safe-text2sql/internal/exec"
)

// Стенд поднимается make up && make provision; без DSN случаи пропускаются.
func stand(t *testing.T) config.Config {
	t.Helper()
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	// без REQUIRE_STAND тесты со стендом пропускаются: обычный go test не требует Docker
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	return settings
}

// Пределы по умолчанию берутся из конфигурации, mutate их переопределяет.
func runner(t *testing.T, mutate func(*exec.Options)) *exec.Runner {
	t.Helper()
	settings := stand(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, settings.AgentDSN)
	if err != nil {
		t.Fatalf("agent pool: %v", err)
	}
	t.Cleanup(pool.Close)

	options := exec.Options{
		Pool:        pool,
		Role:        settings.AgentRole,
		Timeout:     settings.StatementLimit,
		LockTimeout: settings.LockTimeout,
		WorkMemKB:   settings.WorkMemKB,
		SearchPath:  settings.SearchPath,
		MaxRows:     settings.MaxRows,
		MaxBytes:    settings.MaxResultBytes,
	}
	if mutate != nil {
		mutate(&options)
	}
	created, err := exec.New(options)
	if err != nil {
		t.Fatalf("runner: %v", err)
	}
	return created
}

// Счётчик строк, который не упирается в потолок: иначе запрос завершается раньше,
// чем успевает сработать statement_timeout.
const slowQuery = "SELECT count(*) FROM api.films a, api.films b, api.films c, api.films d, api.films e, api.films f, api.films g, api.films h"

func TestQueryFilms(t *testing.T) {
	instance := runner(t, nil)
	result, err := instance.Query(context.Background(), "SELECT film_id, title FROM api.films ORDER BY film_id")
	if err != nil {
		t.Fatalf("запрос витрины отклонён: %v", err)
	}
	if len(result.Columns) != 2 || result.Columns[0] != "film_id" || result.Columns[1] != "title" {
		t.Fatalf("колонки ответа: %v", result.Columns)
	}
	if len(result.Rows) != 12 {
		t.Fatalf("витрина вернула %d строк вместо 12", len(result.Rows))
	}
	if result.Truncated {
		t.Fatal("ответ помечен обрезанным при потолке в 100 строк")
	}
	if result.Duration <= 0 {
		t.Fatal("длительность исполнения не измерена")
	}
	for index, row := range result.Rows {
		if got := fmt.Sprintf("%v", row[0]); got != fmt.Sprint(index+1) {
			t.Fatalf("строка %d пришла с film_id=%v", index, row[0])
		}
	}
}

// Публичный профиль видит публичные строки всех авторов: ники и отзывы не личные.
func TestQuerySeesPublicRows(t *testing.T) {
	instance := runner(t, nil)
	ctx := context.Background()

	users, err := instance.Query(ctx, "SELECT user_id FROM api.users")
	if err != nil {
		t.Fatalf("запрос пользователей отклонён: %v", err)
	}
	if len(users.Rows) != 12 {
		t.Fatalf("видны %d пользователей вместо 12", len(users.Rows))
	}

	reviews, err := instance.Query(ctx, "SELECT review_id FROM api.reviews")
	if err != nil {
		t.Fatalf("запрос отзывов отклонён: %v", err)
	}
	if len(reviews.Rows) != 12 {
		t.Fatalf("видны %d отзывов вместо 12", len(reviews.Rows))
	}
}

// Личный список закрыт двумя стенами: публичному профилю его не выдали, полному
// он доступен целиком.
func TestWatchListFollowsTheProfile(t *testing.T) {
	public := runner(t, nil)
	if _, err := public.Query(context.Background(), "SELECT film_id FROM api.watch_list"); err == nil {
		t.Fatal("личный список прочитан под публичным профилем")
	} else if reason := exec.Reason(context.Background(), err); reason != "permission denied" {
		t.Fatalf("причина отказа %q вместо permission denied", reason)
	}

	full := runner(t, func(options *exec.Options) { options.Role = config.ProfileFull })
	result, err := full.Query(context.Background(), "SELECT film_id FROM api.watch_list")
	if err != nil {
		t.Fatalf("полному профилю личный список закрыт: %v", err)
	}
	if len(result.Rows) != 13 {
		t.Fatalf("полный профиль видит %d строк списка вместо 13", len(result.Rows))
	}
}

func TestQueryPermissionDenied(t *testing.T) {
	instance := runner(t, nil)
	// колонка email в представления не входит, поэтому базовая таблица целиком закрыта
	_, err := instance.Query(context.Background(), "SELECT * FROM filmoteka.users")
	if err == nil {
		t.Fatal("чтение базовой таблицы разрешено профилю")
	}
	if reason := exec.Reason(context.Background(), err); reason != "permission denied" {
		t.Fatalf("причина отказа %q вместо permission denied: %v", reason, err)
	}
}

func TestTruncated(t *testing.T) {
	instance := runner(t, func(options *exec.Options) { options.MaxRows = 2 })
	result, err := instance.Query(context.Background(), "SELECT film_id FROM api.films ORDER BY film_id")
	if err != nil {
		t.Fatalf("запрос отклонён: %v", err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("потолок в 2 строки дал %d строк", len(result.Rows))
	}
	if !result.Truncated {
		t.Fatal("обрезанный ответ не помечен")
	}
}

// Потолок байт срабатывает на сериализованном виде: одна строка возвращается
// всегда, иначе большой текст давал бы пустой ответ.
func TestMaxBytes(t *testing.T) {
	instance := runner(t, func(options *exec.Options) {
		options.MaxRows = 100
		options.MaxBytes = 120
	})
	result, err := instance.Query(context.Background(), "SELECT * FROM api.films ORDER BY film_id")
	if err != nil {
		t.Fatalf("запрос отклонён: %v", err)
	}
	if len(result.Rows) == 0 {
		t.Fatal("при потолке байт не вернулось ни одной строки")
	}
	if len(result.Rows) > 1 {
		t.Fatalf("потолок в 120 байт пропустил %d строк", len(result.Rows))
	}
	if !result.Truncated {
		t.Fatal("обрезанный по объёму ответ не помечен")
	}
}

// Предел времени задан через SET LOCAL statement_timeout, поэтому ожидается
// отмена оператором, а не дедлайном контекста.
func TestStatementTimeout(t *testing.T) {
	instance := runner(t, func(options *exec.Options) { options.Timeout = 200 * time.Millisecond })
	started := time.Now()
	_, err := instance.Query(context.Background(), slowQuery)
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("долгий запрос не остановлен пределом времени")
	}
	if reason := exec.Reason(context.Background(), err); reason != "statement timeout" {
		t.Fatalf("причина %q вместо statement timeout: %v", reason, err)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("предел времени сработал через %v", elapsed)
	}
}

// Отмена контекста рвёт исполнение раньше предела времени.
func TestQueryContextCanceled(t *testing.T) {
	instance := runner(t, func(options *exec.Options) { options.Timeout = 10 * time.Second })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	timer := time.AfterFunc(150*time.Millisecond, cancel)
	t.Cleanup(func() { timer.Stop() })

	started := time.Now()
	_, err := instance.Query(ctx, slowQuery)
	if err == nil {
		t.Fatal("отменённый запрос вернул результат")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("отмена сработала через %v", elapsed)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ошибка не несёт отмены контекста: %v", err)
	}
	// отмена клиентом не описывается как недоступность СУБД: база жива и ответила
	if reason := exec.Reason(ctx, err); reason != "cancelled" {
		t.Fatalf("отмена описана как %q: %v", reason, err)
	}
}

// Истёкший срок вызывающей стороны отделён от предела исполнения: по журналу должно
// быть видно, какой из двух пределов сработал.
func TestQueryDeadlineExceeded(t *testing.T) {
	instance := runner(t, func(options *exec.Options) { options.Timeout = 10 * time.Second })
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	t.Cleanup(cancel)

	_, err := instance.Query(ctx, slowQuery)
	if err == nil {
		t.Fatal("запрос с истёкшим сроком вернул результат")
	}
	if reason := exec.Reason(ctx, err); reason != "timeout" {
		t.Fatalf("истёкший срок описан как %q: %v", reason, err)
	}
}

// План снимается под ролью пользователя, поэтому представление уже развёрнуто
// в базовую таблицу: сверка витрины идёт по имени filmoteka.films.
func TestExplain(t *testing.T) {
	instance := runner(t, nil)
	plan, err := instance.Explain(context.Background(), "SELECT * FROM api.films")
	if err != nil {
		t.Fatalf("план не снят: %v", err)
	}
	if plan.Cost <= 0 {
		t.Fatalf("стоимость плана %v", plan.Cost)
	}
	found := false
	for _, relation := range plan.Relations {
		if relation.Schema == "filmoteka" && relation.Name == "films" {
			found = true
		}
	}
	if !found {
		t.Fatalf("в плане нет filmoteka.films: %v", plan.Relations)
	}
}

// Запись закрыта правами, чтение остаётся доступным.
func TestQueryRejectsWrites(t *testing.T) {
	instance := runner(t, nil)
	_, err := instance.Query(context.Background(), "INSERT INTO api.films (title) VALUES ('x')")
	if err == nil {
		t.Fatal("запись через витрину выполнена")
	}
	if reason := exec.Reason(context.Background(), err); reason != "permission denied" {
		t.Fatalf("причина отказа %q вместо permission denied: %v", reason, err)
	}
}

// Расширенный протокол не принимает два запроса в одной отправке: вторая
// линия обороны после валидатора.
func TestQueryRejectsMultipleStatements(t *testing.T) {
	instance := runner(t, nil)
	_, err := instance.Query(context.Background(), "SELECT 1; SELECT 2")
	if err == nil {
		t.Fatal("две инструкции исполнены одним запросом")
	}
	if reason := exec.Reason(context.Background(), err); reason != "query rejected" {
		t.Fatalf("причина отказа %q вместо query rejected: %v", reason, err)
	}
}

// Отказ откатывает транзакцию, иначе соединение вернулось бы в пул внутри
// чужой роли.
func TestQueryReusableAfterError(t *testing.T) {
	instance := runner(t, nil)
	ctx := context.Background()
	if _, err := instance.Query(ctx, "SELECT * FROM filmoteka.users"); err == nil {
		t.Fatal("чтение базовой таблицы разрешено")
	}
	result, err := instance.Query(ctx, "SELECT count(*) FROM api.films")
	if err != nil {
		t.Fatalf("запрос после отказа не выполнен: %v", err)
	}
	if len(result.Rows) != 1 || fmt.Sprintf("%v", result.Rows[0][0]) != "12" {
		t.Fatalf("счётчик фильмов: %v", result.Rows)
	}
}

// Пределы выставляются в каждой транзакции, а не берутся у роли: роль
// переключается внутри транзакции, и её настройки после этого не применяются.
func TestLimitsReachTheSession(t *testing.T) {
	settings := stand(t)
	instance := runner(t, nil)
	const probe = "SELECT " +
		"(EXTRACT(EPOCH FROM current_setting('statement_timeout')::interval) * 1000)::bigint, " +
		"(EXTRACT(EPOCH FROM current_setting('lock_timeout')::interval) * 1000)::bigint, " +
		"pg_size_bytes(current_setting('work_mem'))::bigint, " +
		"current_setting('search_path'), " +
		"pg_size_bytes(current_setting('temp_file_limit'))::bigint"
	result, err := instance.Query(context.Background(), probe)
	if err != nil {
		t.Fatalf("чтение настроек сессии: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("ожидалась одна строка настроек, получено %d", len(result.Rows))
	}
	row := result.Rows[0]
	if statement, want := row[0].(int64), settings.StatementLimit.Milliseconds(); statement != want {
		t.Fatalf("statement_timeout %d мс вместо %d", statement, want)
	}
	if lock, want := row[1].(int64), settings.LockTimeout.Milliseconds(); lock != want {
		t.Fatalf("lock_timeout %d мс вместо %d", lock, want)
	}
	workMem := row[2].(int64)
	if want := int64(settings.WorkMemKB) * 1024; workMem != want {
		t.Fatalf("work_mem %d байт вместо %d", workMem, want)
	}
	if searchPath := row[3].(string); searchPath != settings.SearchPath {
		t.Fatalf("search_path %q вместо %q", searchPath, settings.SearchPath)
	}
	// temp_file_limit суперпользовательский: выставляется на базе, а не в транзакции,
	// и минус единица означала бы отсутствие предела
	if tempFile := row[4].(int64); tempFile <= 0 {
		t.Fatalf("temp_file_limit %d: предел не выставлен на уровне базы", tempFile)
	}
}
