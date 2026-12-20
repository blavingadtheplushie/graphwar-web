FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /graphwar ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /graphwar /graphwar
COPY web ./web
ENV PORT=8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/graphwar"]
