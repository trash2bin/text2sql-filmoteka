package main

// Прогон корпуса белой комнаты через валидатор на настоящем каталоге витрины.
// Отдельная программа, а не тест: корпус не обязан лежать в дереве тестов, а
// вердикт нужен в файле, чтобы его читали рядом с вердиктом СУБД.
import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/sqlguard"
)

type block struct {
	Name string `json:"name"`
	Why  string `json:"why"`
	SQL  string `json:"sql"`
}

func main() {
	corpusPath := flag.String("corpus", "", "JSON корпуса")
	outPath := flag.String("out", "", "TSV: блок, вердикт, подробность")
	dsn := flag.String("dsn", os.Getenv("DATABASE_AGENT_DSN"), "DSN каталога")
	schema := flag.String("schema", "api", "схема витрины")
	maxRows := flag.Int("max-rows", 100, "потолок строк, как в настройках приложения")
	flag.Parse()
	if *corpusPath == "" || *outPath == "" || *dsn == "" {
		fmt.Fprintln(os.Stderr, "нужны -corpus, -out и DSN")
		os.Exit(2)
	}
	if err := run(*corpusPath, *outPath, *dsn, *schema, *maxRows); err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
}

func run(corpusPath, outPath, dsn, schema string, maxRows int) error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("пул: %w", err)
	}
	defer pool.Close()
	loaded, err := catalog.Load(ctx, pool, schema)
	if err != nil {
		return fmt.Errorf("каталог: %w", err)
	}
	guard, err := sqlguard.New(loaded.Relations, sqlguard.DefaultFunctions, sqlguard.DefaultOperators,
		sqlguard.DefaultTypes, maxRows)
	if err != nil {
		return fmt.Errorf("валидатор: %w", err)
	}
	raw, err := os.ReadFile(corpusPath)
	if err != nil {
		return err
	}
	var corpus []block
	if err := json.Unmarshal(raw, &corpus); err != nil {
		return fmt.Errorf("корпус: %w", err)
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer out.Close()
	pass, refuse := 0, 0
	for _, item := range corpus {
		canonical, err := guard.Check(item.SQL)
		if err != nil {
			refuse++
			fmt.Fprintf(out, "%s\tотказ\t%s\n", item.Name, err.Error())
			continue
		}
		pass++
		fmt.Fprintf(out, "%s\tпропуск\t%s\n", item.Name, canonical)
	}
	fmt.Printf("корпус %d: пропуск %d, отказ %d, отношений в каталоге %d\n",
		len(corpus), pass, refuse, len(loaded.Relations))
	return nil
}
