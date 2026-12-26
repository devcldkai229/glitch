# syntax=docker/dockerfile:1

FROM golang:1.26.12-alpine AS build
# Built from the repository root (GL-ADR-050): the shared module is a local replace.
WORKDIR /src/services/subscription
COPY libs/go/platform /src/libs/go/platform
COPY services/subscription/go.mod services/subscription/go.sum* ./
RUN go mod download
COPY services/subscription/ ./
# Every unit (api, workers, migrate) in one image; Kubernetes picks the
# command per Deployment/Job (platform/kubernetes).
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
USER nonroot:nonroot
EXPOSE 8086
ENTRYPOINT ["/app/api"]
