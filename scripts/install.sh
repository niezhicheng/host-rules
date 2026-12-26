#!/usr/bin/env bash
# 在 Linux 上安装或升级主机规则控制面。
# 已解压的发布包可直接运行本脚本；也可以从发布页下载后执行。
set -euo pipefail

VERSION="${HOSTRULE_VERSION:-v0.1.0}"
PORT="${HOSTRULE_PORT:-18880}"
PREFIX="${HOSTRULE_PREFIX:-/opt/host-rules}"
CONFIG_DIR="${HOSTRULE_CONFIG_DIR:-/etc/host-rules}"
DATA_DIR="${HOSTRULE_DATA_DIR:-/var/lib/host-rules}"
UNIT_NAME="${HOSTRULE_UNIT:-host-rules-control.service}"
SERVICE_USER="${HOSTRULE_USER:-hostrules-control}"
GITHUB_REPO="${HOSTRULE_GITHUB_REPO:-niezhicheng/host-rules}"
GITEE_REPO="${HOSTRULE_GITEE_REPO:-pveui/host-rules}"

log() { printf '%s\n' "$*"; }
fail() { printf '%s\n' "$*" >&2; exit 1; }

need_root() {
  if [ "$(id -u)" -ne 0 ]; then
    fail "请用 root 运行安装脚本"
  fi
}

arch_name() {
  case "$(uname -m)" in
    x86_64|amd64) printf 'amd64\n' ;;
    aarch64|arm64) printf 'arm64\n' ;;
    *) fail "不支持的架构：$(uname -m)" ;;
  esac
}

primary_ip() {
  if [ -n "${HOSTRULE_HOST:-}" ]; then
    printf '%s\n' "$HOSTRULE_HOST"
    return
  fi
  local ip=""
  if command -v ip >/dev/null 2>&1; then
    ip="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i <= NF; i++) if ($i == "src") { print $(i + 1); exit }}')"
  fi
  if [ -z "$ip" ] && command -v hostname >/dev/null 2>&1; then
    ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  fi
  [ -n "$ip" ] || fail "无法识别本机地址，请设置 HOSTRULE_HOST"
  printf '%s\n' "$ip"
}

script_dir() {
  local source="${BASH_SOURCE[0]}"
  while [ -L "$source" ]; do
    source="$(readlink "$source")"
  done
  cd "$(dirname "$source")" && pwd
}

local_release() {
  local dir
  dir="$(script_dir)"
  if [ -x "$dir/../host-rule-server" ] && [ -f "$dir/../web/dist/index.html" ]; then
    cd "$dir/.." && pwd
    return
  fi
  if [ -n "${HOSTRULE_PACKAGE:-}" ]; then
    printf '%s\n' "$HOSTRULE_PACKAGE"
    return
  fi
  return 1
}

download() {
  local dest="$1" arch url
  arch="$(arch_name)"
  local file="host-rules-linux-${arch}.tar.gz"
  local urls=()
  if [ -n "${HOSTRULE_DOWNLOAD_URL:-}" ]; then
    urls+=("$HOSTRULE_DOWNLOAD_URL")
  else
    urls+=(
      "https://github.com/${GITHUB_REPO}/releases/download/${VERSION}/${file}"
      "https://gitee.com/${GITEE_REPO}/releases/download/${VERSION}/${file}"
    )
  fi
  for url in "${urls[@]}"; do
    log "下载 ${url}"
    if curl -fL --retry 2 --connect-timeout 15 -o "$dest" "$url"; then
      return
    fi
  done
  fail "下载发布包失败。可设置 HOSTRULE_DOWNLOAD_URL 指向 ${file}"
}

prepare_source() {
  local work="$1" source
  if source="$(local_release)"; then
    if [ -d "$source" ]; then
      printf '%s\n' "$source"
      return
    fi
    mkdir -p "$work/unpack"
    tar -xzf "$source" -C "$work/unpack"
  else
    download "$work/release.tar.gz"
    mkdir -p "$work/unpack"
    tar -xzf "$work/release.tar.gz" -C "$work/unpack"
  fi
  local found
  found="$(find "$work/unpack" -maxdepth 2 -type f -name host-rule-server | head -n 1)"
  [ -n "$found" ] || fail "发布包里没有 host-rule-server"
  dirname "$found"
}

ensure_user() {
  if ! id "$SERVICE_USER" >/dev/null 2>&1; then
    useradd --system --home-dir "$DATA_DIR" --shell /sbin/nologin "$SERVICE_USER"
  fi
}

write_cert() {
  local dir="$1" host="$2" conf="$1/openssl.cnf"
  local san="DNS:${host}"
  if [[ "$host" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    san="IP:${host},DNS:${host}"
  fi
  cat > "$conf" <<EOF
[req]
distinguished_name = dn
prompt = no
[dn]
CN = Host Rules
[ca]
basicConstraints = critical,CA:TRUE
keyUsage = critical,keyCertSign,cRLSign
[server]
basicConstraints = CA:FALSE
keyUsage = digitalSignature,keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = ${san}
[identity]
basicConstraints = critical,CA:TRUE
keyUsage = critical,keyCertSign,cRLSign
EOF
  openssl req -new -x509 -days 3650 -nodes -newkey rsa:2048 \
    -keyout "$dir/ca.key" -out "$dir/ca.crt" -config "$conf" -extensions ca >/dev/null 2>&1
  openssl req -new -nodes -newkey rsa:2048 -keyout "$dir/server.key" -out "$dir/server.csr" \
    -subj "/CN=${host}/O=Host Rules" >/dev/null 2>&1
  openssl x509 -req -days 825 -in "$dir/server.csr" -CA "$dir/ca.crt" -CAkey "$dir/ca.key" \
    -CAcreateserial -out "$dir/server.crt" -extfile "$conf" -extensions server >/dev/null 2>&1
  openssl ecparam -name prime256v1 -genkey -noout -out "$dir/identity-ca.key"
  openssl req -new -x509 -days 3650 -key "$dir/identity-ca.key" -out "$dir/identity-ca.crt" \
    -config "$conf" -extensions identity >/dev/null 2>&1
  rm -f "$dir/server.csr" "$dir/ca.srl" "$conf"
}

identity_ready() {
  local key="$1"
  [ -f "$key" ] || return 1
  openssl pkey -in "$key" -pubout -text -noout 2>/dev/null | grep -q "ASN1 OID: prime256v1"
}

ensure_certs() {
  local host="$1" tls="$CONFIG_DIR/tls" stage
  install -d -m 0750 -o root -g "$SERVICE_USER" "$CONFIG_DIR" "$tls"
  if [ -f "$tls/server.crt" ] && [ -f "$tls/server.key" ] && [ -f "$tls/ca.crt" ] &&
    [ -f "$tls/identity-ca.crt" ] && identity_ready "$tls/identity-ca.key"; then
    return
  fi
  stage="$(mktemp -d)"
  write_cert "$stage" "$host"
  if [ ! -f "$tls/server.crt" ] || [ ! -f "$tls/server.key" ] || [ ! -f "$tls/ca.crt" ]; then
    install -m 0644 -o root -g "$SERVICE_USER" "$stage/ca.crt" "$tls/ca.crt"
    install -m 0644 -o root -g "$SERVICE_USER" "$stage/server.crt" "$tls/server.crt"
    install -m 0640 -o root -g "$SERVICE_USER" "$stage/server.key" "$tls/server.key"
  fi
  install -m 0644 -o root -g "$SERVICE_USER" "$stage/identity-ca.crt" "$tls/identity-ca.crt"
  install -m 0640 -o root -g "$SERVICE_USER" "$stage/identity-ca.key" "$tls/identity-ca.key"
  rm -rf "$stage"
}

ensure_password() {
  local env_file="$CONFIG_DIR/control.env"
  if [ -f "$env_file" ] && grep -q '^HOSTRULE_ADMIN_PASSWORD=.' "$env_file"; then
    FIRST_INSTALL=0
    return
  fi
  FIRST_INSTALL=1
  ADMIN_PASSWORD="$(openssl rand -hex 24)"
}

write_env() {
  local host="$1" release="$2" env_file="$CONFIG_DIR/control.env"
  local password
  if [ "$FIRST_INSTALL" -eq 1 ]; then
    password="$ADMIN_PASSWORD"
  else
    password="$(awk -F= '/^HOSTRULE_ADMIN_PASSWORD=/{print substr($0, index($0, $2)); exit}' "$env_file")"
  fi
  umask 077
  cat > "$env_file" <<EOF
HOSTRULE_ADMIN_PASSWORD=${password}
HOSTRULE_SQLITE_PATH=${DATA_DIR}
HOSTRULE_SQLITE_DB_NAME=hostrules
HOSTRULE_SYSTEM_WEB_DIR=${release}/web/dist
HOSTRULE_AGENT_BIN_DIR=${release}/bin
HOSTRULE_SYSTEM_ADDR=0.0.0.0:${PORT}
HOSTRULE_SYSTEM_TLS_CERT=${CONFIG_DIR}/tls/server.crt
HOSTRULE_SYSTEM_TLS_KEY=${CONFIG_DIR}/tls/server.key
HOSTRULE_AGENT_CA=${CONFIG_DIR}/tls/ca.crt
HOSTRULE_AGENT_IDENTITY_CA=${CONFIG_DIR}/tls/identity-ca.crt
HOSTRULE_AGENT_IDENTITY_KEY=${CONFIG_DIR}/tls/identity-ca.key
GIN_MODE=release
EOF
  chown root:"$SERVICE_USER" "$env_file"
  chmod 0640 "$env_file"
}

install_release() {
  local source="$1" stamp release
  stamp="$(date +%Y%m%d%H%M%S)"
  release="$PREFIX/releases/release.${VERSION}.${stamp}"
  install -d -m 0755 "$PREFIX/releases" "$release/bin" "$release/web"
  install -m 0755 "$source/host-rule-server" "$release/host-rule-server"
  cp -a "$source/web/dist" "$release/web/dist"
  if [ -d "$source/bin" ]; then
    cp -a "$source/bin/." "$release/bin/"
  fi
  chmod 0755 "$release/host-rule-server"
  find "$release/bin" -type f -exec chmod 0755 {} +
  chown -R root:root "$release"
  ln -sfn "$release" "$PREFIX/current"
  printf '%s\n' "$release"
}

write_unit() {
  cat > "/etc/systemd/system/${UNIT_NAME}" <<EOF
[Unit]
Description=Host Rules Control Plane
After=network.target

[Service]
Type=simple
User=${SERVICE_USER}
Group=${SERVICE_USER}
WorkingDirectory=${PREFIX}/current
EnvironmentFile=${CONFIG_DIR}/control.env
ExecStart=${PREFIX}/current/host-rule-server
Restart=on-failure
RestartSec=3
TimeoutStopSec=10
NoNewPrivileges=yes
PrivateTmp=yes
UMask=0077

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable "$UNIT_NAME" >/dev/null
}

open_firewall() {
  if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld; then
    firewall-cmd --add-port="${PORT}/tcp" --permanent >/dev/null
    firewall-cmd --reload >/dev/null
  fi
}

wait_ready() {
  local i
  for i in $(seq 1 30); do
    if curl -kfsS "https://127.0.0.1:${PORT}/" >/dev/null 2>&1; then
      return
    fi
    sleep 1
  done
  systemctl --no-pager --full status "$UNIT_NAME" >&2 || true
  fail "控制面没有在端口 ${PORT} 就绪"
}

uninstall() {
  need_root
  systemctl disable --now "$UNIT_NAME" >/dev/null 2>&1 || true
  rm -f "/etc/systemd/system/${UNIT_NAME}"
  systemctl daemon-reload >/dev/null 2>&1 || true
  rm -rf "$PREFIX"
  if [ "${HOSTRULE_PURGE:-0}" = "1" ]; then
    rm -rf "$CONFIG_DIR" "$DATA_DIR"
    if id "$SERVICE_USER" >/dev/null 2>&1; then
      userdel "$SERVICE_USER" >/dev/null 2>&1 || true
    fi
  fi
  log "已停止并移除控制面程序"
  if [ "${HOSTRULE_PURGE:-0}" != "1" ]; then
    log "数据库和证书仍保留在 ${DATA_DIR} 与 ${CONFIG_DIR}"
  fi
}

install_control() {
  need_root
  command -v curl >/dev/null || fail "需要 curl"
  command -v openssl >/dev/null || fail "需要 openssl"
  command -v tar >/dev/null || fail "需要 tar"
  command -v systemctl >/dev/null || fail "需要 systemd"
  local host source release
  host="$(primary_ip)"
  WORK="$(mktemp -d)"
  trap 'rm -rf "$WORK"' EXIT
  source="$(prepare_source "$WORK")"
  [ -x "$source/host-rule-server" ] || fail "host-rule-server 不可执行"
  [ -f "$source/web/dist/index.html" ] || fail "发布包缺少管理页面"
  ensure_user
  install -d -m 0700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$DATA_DIR"
  ensure_certs "$host"
  ensure_password
  release="$(install_release "$source")"
  write_env "$host" "$release"
  write_unit
  open_firewall
  systemctl restart "$UNIT_NAME"
  wait_ready
  log "控制面已启动"
  log "控制台：https://${host}:${PORT}"
  log "账号：admin"
  if [ "$FIRST_INSTALL" -eq 1 ]; then
    log "密码：${ADMIN_PASSWORD}"
    log "密码也保存在 ${CONFIG_DIR}/control.env"
  else
    log "管理员密码保持不变，见 ${CONFIG_DIR}/control.env"
  fi
  log "浏览器首次访问需要信任 ${CONFIG_DIR}/tls/ca.crt，或接受该站点的证书提示。"
  log "然后在「主机列表」添加主机并安装 Agent。"
}

case "${1:-install}" in
  install) install_control ;;
  uninstall) uninstall ;;
  *) fail "用法：$0 [install|uninstall]" ;;
esac
