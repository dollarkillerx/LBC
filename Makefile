# Docker image name and tag
IMAGE_NAME := lbc
IMAGE_TAG := latest

# Build Docker image
build:
	@echo "Building Docker image..."
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Build Docker image with no cache
build-nocache:
	@echo "Building Docker image (no cache)..."
	docker build --no-cache -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Run with docker-compose
up:
	docker-compose up -d

# Stop docker-compose
down:
	docker-compose down

# View logs
logs:
	docker-compose logs -f

# Rebuild and restart
restart: down build up

# Push to registry (configure registry first)
push:
	docker push $(IMAGE_NAME):$(IMAGE_TAG)

# Clean Docker images
clean:
	docker rmi $(IMAGE_NAME):$(IMAGE_TAG) || true

.PHONY: build build-nocache up down logs restart push clean