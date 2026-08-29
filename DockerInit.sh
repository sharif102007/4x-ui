#!/bin/sh
set -eu

TARGETARCH="${1:-}"
TARGETVARIANT="${2:-}"

case "$TARGETARCH" in
    amd64)
        XRAY_ARCH="64"
        BINARY_NAME="xray-linux-amd64"
        ;;
    386|i386)
        XRAY_ARCH="32"
        BINARY_NAME="xray-linux-386"
        ;;
    arm64|aarch64)
        XRAY_ARCH="arm64-v8a"
        BINARY_NAME="xray-linux-arm64"
        ;;
    arm)
        case "$TARGETVARIANT" in
            v6)
                XRAY_ARCH="arm32-v6"
                ;;
            v7|"")
                XRAY_ARCH="arm32-v7a"
                ;;
            *)
                echo "Unsupported ARM variant: $TARGETVARIANT" >&2
                exit 1
                ;;
        esac
        # runtime.GOARCH is "arm" for both v6 and v7, so the panel looks for this name.
        BINARY_NAME="xray-linux-arm"
        ;;
    armv6)
        XRAY_ARCH="arm32-v6"
        BINARY_NAME="xray-linux-arm"
        ;;
    armv7|arm32)
        XRAY_ARCH="arm32-v7a"
        BINARY_NAME="xray-linux-arm"
        ;;
    *)
        echo "Unsupported Docker target architecture: $TARGETARCH${TARGETVARIANT:+/$TARGETVARIANT}" >&2
        exit 1
        ;;
esac

mkdir -p build/bin
cd build/bin

required_download() {
    url="$1"
    output="$2"
    curl --fail --location --silent --show-error \
        --retry 5 --retry-all-errors --retry-delay 2 \
        --connect-timeout 20 --max-time 300 \
        -o "$output" "$url"
}

optional_download() {
    url="$1"
    output="$2"
    if ! required_download "$url" "$output"; then
        echo "Warning: optional rule database unavailable: $url" >&2
        rm -f "$output"
    fi
}

XRAY_VERSION="v26.4.25"
XRAY_ZIP="Xray-linux-${XRAY_ARCH}.zip"
required_download "https://github.com/XTLS/Xray-core/releases/download/${XRAY_VERSION}/${XRAY_ZIP}" "$XRAY_ZIP"
unzip -oq "$XRAY_ZIP"
rm -f "$XRAY_ZIP" geoip.dat geosite.dat
mv xray "$BINARY_NAME"
chmod +x "$BINARY_NAME"

required_download "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geoip.dat" geoip.dat
required_download "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat" geosite.dat
optional_download "https://github.com/chocolate4u/Iran-v2ray-rules/releases/latest/download/geoip.dat" geoip_IR.dat
optional_download "https://github.com/chocolate4u/Iran-v2ray-rules/releases/latest/download/geosite.dat" geosite_IR.dat
optional_download "https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat" geoip_RU.dat
optional_download "https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geosite.dat" geosite_RU.dat
