# syntax=docker/dockerfile:1

FROM golang:1.26.11-alpine AS build
# Built from the repository root (GL-ADR-050): the shared module is a local replace.
WORKDIR /src/services/gateway-auth
COPY libs/go/platform /src/libs/go/platform
COPY services/gateway-auth/go.mod services/gateway-auth/go.sum* ./
RUN go mod download
COPY services/gateway-auth/ ./
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

# Alpine keeps wget for Compose healthchecks (ForwardAuth is critical path).
FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
  && adduser -D -H -u 65532 nonroot
COPY --from=build /out/api /api
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
