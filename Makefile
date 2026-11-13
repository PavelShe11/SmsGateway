.PHONY: swagger
swagger:
	cd backend && swag init -g cmd/app/main.go -o docs --parseDependency --parseInternal

.PHONY: up
up:
	docker compose up -d --build

.PHONY: down
down:
	docker compose down

.PHONY: up-debug
up-debug:
	docker compose -f docker-compose.yaml -f docker-compose.debug.yaml up -d --build

.PHONY: down-debug
down-debug:
	docker compose -f docker-compose.yaml -f docker-compose.debug.yaml down

.PHONY: up-multi
up-multi:
	docker compose up -d --build --scale sms-gateway-service=2

OBS = -f docker-compose.yaml -f docker-compose.observability.yaml

.PHONY: up-obs
up-obs:
	docker compose $(OBS) up -d --build

.PHONY: up-obs-multi
up-obs-multi:
	docker compose $(OBS) up -d --build --scale sms-gateway-service=2

# make down контейнеры стека не останавливает: их нет в основном compose-файле.
.PHONY: down-obs
down-obs:
	docker compose $(OBS) down

LT = $(OBS) -f docker-compose.loadtest.yaml

.PHONY: perf-up perf-seed perf-snapshot perf-smoke perf-load perf-soak perf-spike perf-failover perf-stress-prod perf-stress-free perf-scalability
perf-up:
	docker compose $(LT) up -d --build --scale sms-gateway-service=$(or $(INSTANCES),2)

perf-seed:
	@set -a; . ./.env; set +a; docker compose $(LT) exec -T sms-gateway-db psql -U $$DB_USER -d $$DB_NAME -v webhook_delay=50ms < perf/seed/seed.sql

perf-snapshot:
	perf/snapshot.sh dump

perf-smoke perf-load perf-soak perf-spike perf-failover perf-stress-prod perf-stress-free:
	perf/run.sh $(subst perf-,,$@) $(INSTANCES)

perf-scalability:
	for n in 1 2 3 4 5; do perf/run.sh scalability $$n || exit 1; done
