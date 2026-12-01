FROM golang:1.26 AS build
WORKDIR /app
COPY . .
RUN go run github.com/a-h/templ/cmd/templ@latest generate && go build -o /server ./cmd/server
FROM gcr.io/distroless/base-debian12
COPY --from=build /server /server
COPY migrations /migrations
CMD ["/server"]
