
ARG GO_VERSION=1.26.0
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod/ \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=bind,source=go.mod,target=go.mod \
    go mod download -x
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod/ \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=bind,source=go.mod,target=go.mod \
    --mount=type=bind,source=./internal/,target=./internal/ \
    --mount=type=bind,source=./cmd/app/,target=./cmd/app/ \
    --mount=type=bind,source=./utils/,target=./utils/ \
    --mount=type=bind,source=./docs/,target=./docs/ \
    CGO_ENABLED=0 GOARCH=$TARGETARCH go build -o /bin/server ./cmd/app/main.go

FROM alpine:latest AS final
RUN --mount=type=cache,target=/var/cache/apk \
    apk --update add \
        ca-certificates \
        tzdata \
        && \
        update-ca-certificates
ARG UID=10001
RUN adduser \
    --disabled-password \
    --gecos "" \
    --home "/nonexistent" \
    --shell "/sbin/nologin" \
    --no-create-home \
    --uid "${UID}" \
    appuser
USER appuser
COPY --from=build /bin/server /bin/
COPY ./db/migrations ./migrations
EXPOSE 80
ENTRYPOINT [ "/bin/server" ]

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build-debug
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod/ \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=bind,source=go.mod,target=go.mod \
    go mod download -x
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod/ \
    CGO_ENABLED=0 GOARCH=$TARGETARCH GOBIN=/bin go install github.com/go-delve/delve/cmd/dlv@latest
RUN --mount=type=cache,target=/go/pkg/mod/ \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=bind,source=go.mod,target=go.mod \
    --mount=type=bind,source=./internal/,target=./internal/ \
    --mount=type=bind,source=./cmd/app/,target=./cmd/app/ \
    --mount=type=bind,source=./utils/,target=./utils/ \
    --mount=type=bind,source=./docs/,target=./docs/ \
    CGO_ENABLED=0 GOARCH=$TARGETARCH go build -gcflags "all=-N -l" -o /bin/server ./cmd/app/main.go

FROM alpine:latest AS final-debug
RUN --mount=type=cache,target=/var/cache/apk \
    apk --update add \
        ca-certificates \
        tzdata \
        && \
        update-ca-certificates
ARG UID=10001
RUN adduser \
    --disabled-password \
    --gecos "" \
    --home "/nonexistent" \
    --shell "/sbin/nologin" \
    --no-create-home \
    --uid "${UID}" \
    appuser
USER appuser
COPY --from=build-debug /bin/server /bin/
COPY --from=build-debug /bin/dlv /bin/
COPY ./db/migrations ./migrations
EXPOSE 80
EXPOSE 40000
ENTRYPOINT [ "/bin/dlv", "exec", "/bin/server", "--headless", "--listen=:40000", "--api-version=2", "--accept-multiclient", "--continue", "--log" ]
