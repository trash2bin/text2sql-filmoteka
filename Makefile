COMPOSE := docker-compose -f deploy/docker-compose.yml

.PHONY: up down reset psql provision check-privileges test-db verify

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
