# ========================================================
# Stage: Builder
# ========================================================
FROM golang:1.23-alpine AS builder
WORKDIR /app
ARG TARGETARCH
ARG TARGETVARIANT

RUN apk --no-cache --update add \
  build-base \
  gcc \
  curl \
  unzip

COPY . .

ENV CGO_ENABLED=1
ENV CGO_CFLAGS="-D_LARGEFILE64_SOURCE"
RUN go build -ldflags "-w -s" -o build/x-ui main.go
RUN sh ./DockerInit.sh "$TARGETARCH" "$TARGETVARIANT"

# ========================================================
# Stage: Final Image of 4x-ui
# ========================================================
FROM alpine
ENV TZ=Asia/Tehran
WORKDIR /app

RUN apk add --no-cache --update \
  ca-certificates \
  tzdata \
  bash \
  curl \
  nftables \
  iproute2 \
  openssl

COPY --from=builder /app/build/ /app/
COPY --from=builder /app/DockerEntrypoint.sh /app/
COPY --from=builder /app/x-ui.sh /usr/bin/x-ui
COPY --from=builder /app/network-optimize.sh /app/
COPY --from=builder /app/limits-diag.sh /app/
COPY --from=builder /app/4xui-shaper.sh /app/


# Optional IP-limit support is separate from the speed limiter.
ARG WITH_FAIL2BAN=false
RUN if [ "$WITH_FAIL2BAN" = true ]; then apk add --no-cache fail2ban && rm -f /etc/fail2ban/jail.d/alpine-ssh.conf; fi

RUN chmod +x \
  /app/DockerEntrypoint.sh \
  /app/x-ui \
  /app/network-optimize.sh \
  /app/limits-diag.sh \
  /app/4xui-shaper.sh \
  /usr/bin/x-ui

ENV XUI_ENABLE_FAIL2BAN="false"
ENV XUI_MAIN_FOLDER="/app"
EXPOSE 2053
VOLUME [ "/etc/x-ui" ]
CMD [ "./x-ui" ]
ENTRYPOINT [ "/app/DockerEntrypoint.sh" ]
