FROM golang:1.26 AS build
WORKDIR /app
COPY . .
# Tailwind CLI (linux x64; asumsi build/publish di linux amd64)
RUN curl -sL -o /tmp/tailwindcss https://github.com/tailwindlabs/tailwindcss/releases/download/v4.3.5/tailwindcss-linux-x64 \
 && chmod +x /tmp/tailwindcss \
 && /tmp/tailwindcss -i web/assets/input.css -o web/static/app.css --minify
RUN go run github.com/a-h/templ/cmd/templ@latest generate && go build -o /server ./cmd/server
FROM gcr.io/distroless/base-debian12
COPY --from=build /server /server
COPY --from=build /app/web/static /web/static
COPY migrations /migrations
WORKDIR /
CMD ["/server"]
