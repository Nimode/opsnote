FROM node:24-alpine AS webui-builder
WORKDIR /app/ui
COPY ui/package.json ui/package-lock.json ui/.npmrc ./
RUN npm ci
COPY . /app/
RUN npm run build



FROM golang:1.26.12-alpine AS server-builder
WORKDIR /app
COPY . /app/
RUN rm -rf /app/ui/dist
COPY --from=webui-builder /app/ui/dist /app/ui/dist
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o certimate



FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=server-builder /app/certimate .
EXPOSE 8090
ENTRYPOINT ["./certimate", "serve", "--http", "0.0.0.0:8090"]
