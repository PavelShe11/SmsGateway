ARG GO_VERSION=1.26.0
FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY main.go ./main.go
RUN CGO_ENABLED=0 go build -o /webhook-stub main.go
FROM scratch
COPY --from=build /webhook-stub /webhook-stub
EXPOSE 8080
ENTRYPOINT ["/webhook-stub"]
