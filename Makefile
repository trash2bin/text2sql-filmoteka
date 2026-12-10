COMPOSE := docker-compose -f deploy/docker-compose.yml

.PHONY: up down reset psql provision check-privileges test-db verify check web run run-scripted run-question test-go

up:
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down

reset:
	$(COMPOSE) down -v
	$(MAKE) up
	$(MAKE) provision

psql:
	$(COMPOSE) exec postgres psql -U lab -d filmoteka

provision:
	./scripts/provision.sh

check-privileges:
	./scripts/check-privileges.sh

test-db:
	./scripts/run-db-tests.sh

verify: check-privileges test-db

check:
	./scripts/check.sh

web:
	cd web && npm install && npm run build

run:
	go run ./cmd/server

run-scripted:
	LLM_SCRIPT=configs/scripted.json go run ./cmd/server

# сценарий встречного вопроса: модель уточняет, ждёт ответа и продолжает
run-question:
	LLM_SCRIPT=configs/scripted-question.json go run ./cmd/server

test-go:
	go test ./...
