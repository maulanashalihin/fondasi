FROM golang:1.26 AS build
WORKDIR /app
COPY . .
RUN go run ./scripts/dev generate && go build -o /server ./cmd/server
FROM gcr.io/distroless/base-debian12
COPY --from=build /server /server
COPY --from=build /app/web/static /web/static
COPY migrations /migrations
WORKDIR /
CMD ["/server"]
