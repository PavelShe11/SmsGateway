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
