FROM golang:1.27-alpine AS build
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
ENV CGO_ENABLED=0
RUN go build -trimpath -o /out/api . && \
    go build -trimpath -o /out/migrate ./cmd/migrate && \
    go build -trimpath -o /out/incidentlab ./cmd/incidentlab

FROM alpine:3.23
WORKDIR /app/apps/api
COPY --from=build /out/ /usr/local/bin/
COPY database/migrations/ /app/database/migrations/
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/api"]
