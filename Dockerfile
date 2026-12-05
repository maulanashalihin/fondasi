FROM golang:1.26 AS build
ENV CGO_ENABLED=0
WORKDIR /app
COPY . .
# files may arrive mode 600 from some checkouts/tools — nonroot must read them
RUN go run ./scripts/dev assets && go build -trimpath -o /server ./cmd/server \
 && chmod -R a+rX /server /app/web/static /app/web/public /app/migrations
FROM gcr.io/distroless/base-debian12
COPY --from=build /server /server
COPY --from=build /app/web/static /web/static
COPY --from=build /app/web/public /web/public
COPY --from=build --chown=65532:65532 /app/migrations /migrations
USER nonroot
WORKDIR /
EXPOSE 8080
CMD ["/server"]
