# --- Stage 1: Build frontend ---
FROM node:20-alpine AS frontend-build
WORKDIR /app/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# --- Stage 2: Build backend ---
FROM golang:1.22-alpine AS backend-build
WORKDIR /app
# Install git (needed by go mod download for some deps)
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o /shipyard ./cmd/server

# --- Stage 3: Runtime image ---
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 1000 app && adduser -u 1000 -G app -D app
WORKDIR /app
COPY --from=backend-build /shipyard .
COPY --from=frontend-build /app/frontend/dist ./static
RUN mkdir -p /etc/shipyard && chown -R app:app /app /etc/shipyard
USER app
EXPOSE 8080
ENTRYPOINT ["/app/shipyard"]
