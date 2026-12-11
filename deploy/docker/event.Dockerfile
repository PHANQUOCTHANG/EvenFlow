# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src
# Workspace Go doc go.mod/go.sum cua CA 9 module trong go.work, nen copy du go.mod + go.sum*.
COPY go.work go.work.sum ./
COPY services/gateway/go.mod services/gateway/go.sum* services/gateway/
COPY services/identity/go.mod services/identity/go.sum* services/identity/
COPY services/event/go.mod services/event/go.sum* services/event/
COPY services/waitingroom/go.mod services/waitingroom/go.sum* services/waitingroom/
COPY services/ticketing/go.mod services/ticketing/go.sum* services/ticketing/
COPY services/payment/go.mod services/payment/go.sum* services/payment/
COPY services/antibot/go.mod services/antibot/go.sum* services/antibot/
COPY services/notification/go.mod services/notification/go.sum* services/notification/
COPY libs ./libs
COPY services/event ./services/event
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd services/event && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/prewarm ./cmd/prewarm

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
COPY --from=build /out/prewarm /prewarm
# Dang so (65532 = nonroot cua distroless, cung uid): runAsNonRoot cua kubelet chi doc Config.User. AC-13.
USER 65532:65532
EXPOSE 8084
ENTRYPOINT ["/server"]
