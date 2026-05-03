.PHONY: swagger
swagger:
	cd backend && swag init -g cmd/app/main.go -o docs --parseDependency --parseInternal

.PHONY: up
up:
	docker compose up -d --build

.PHONY: down
down:
	docker compose down

.PHONY: downAndUp
downAndUp: down up

.PHONY: restart
restart: swagger down up