# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

# Alpine keeps wget for Compose healthchecks (ForwardAuth is critical path).
FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
  && adduser -D -H -u 65532 nonroot
COPY --from=build /out/api /api
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
