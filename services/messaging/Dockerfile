# syntax=docker/dockerfile:1

FROM golang:1.26.11-alpine AS build
# Built from the repository root (GL-ADR-050): the shared module is a local replace.
WORKDIR /src/services/messaging
COPY libs/go/platform /src/libs/go/platform
COPY services/messaging/go.mod services/messaging/go.sum* ./
RUN go mod download
COPY services/messaging/ ./
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
USER nonroot:nonroot
EXPOSE 8083
ENTRYPOINT ["/api"]
