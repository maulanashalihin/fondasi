FROM golang:1.26 AS build
ENV CGO_ENABLED=0
WORKDIR /app
COPY . .
RUN go run ./scripts/dev assets && go build -trimpath -o /server ./cmd/server
FROM gcr.io/distroless/base-debian12
COPY --from=build /server /server
COPY --from=build /app/web/static /web/static
COPY migrations /migrations
WORKDIR /
EXPOSE 8080
CMD ["/server"]
