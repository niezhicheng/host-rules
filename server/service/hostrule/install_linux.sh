set -eu
umask 077
base=/opt/hostrule-agent
unit=hostrule-agent.service
unit_file=/etc/systemd/system/$unit
id=$1

if [ -L "$base" ]; then
    printf '%s\n' "拒绝写入符号链接形式的安装目录" >&2
    exit 1
fi
install -d -m 0700 "$base"
exec 9>"$base/install.lock"
if ! flock -n 9; then
    printf '%s\n' "目标主机正在安装 Agent" >&2
    exit 1
fi

previous=$(readlink "$base/current" || true)
if [ -e "$base/current" ] || [ -L "$base/current" ] || [ -e "$unit_file" ] || [ -L "$unit_file" ]; then
    if [ -z "$previous" ] || [ ! -f "$base/current/host-id" ] ||
        [ "$(cat "$base/current/host-id")" != "$id" ] || [ -L "$unit_file" ]; then
        printf '%s\n' "已有不同主机 ID 的 Agent 或外部管理的 systemd 服务" >&2
        exit 1
    fi
fi

stage=$(mktemp -d "$base/release.XXXXXXXX")
switched=0
added_unit=0
committed=0
cleanup() {
    result=$?
    trap - EXIT
    if [ "$committed" -eq 0 ]; then
        if [ "$switched" -eq 1 ]; then
            if [ -n "$previous" ]; then
                ln -s "$previous" "$stage/rollback"
                mv -Tf "$stage/rollback" "$base/current"
                systemctl restart "$unit" >/dev/null 2>&1 || true
            else
                systemctl disable --now "$unit" >/dev/null 2>&1 || true
                rm -f "$base/current"
            fi
        fi
        if [ "$added_unit" -eq 1 ]; then
            rm -f "$unit_file"
            systemctl daemon-reload >/dev/null 2>&1 || true
        fi
        rm -rf "$stage"
    fi
    exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
tar -xf - -C "$stage"
chmod 0700 "$stage/host-agent"
chmod 0600 "$stage/agent.env" "$stage/agent.crt" "$stage/agent.key"
printf '%s\n' "$id" > "$stage/host-id"
if ! "$stage/host-agent" -h </dev/null >/dev/null 2>&1; then
    printf '%s\n' "Agent 二进制无法在目标主机运行" >&2
    exit 1
fi

if [ -f "$unit_file" ]; then
    if ! cmp -s "$stage/$unit" "$unit_file"; then
        printf '%s\n' "已存在与安装包不同的 systemd 服务文件" >&2
        exit 1
    fi
else
    install -m 0644 "$stage/$unit" "$unit_file"
    added_unit=1
    systemctl daemon-reload
fi
ln -s "$stage" "$stage/next"
mv -Tf "$stage/next" "$base/current"
switched=1
systemctl restart "$unit"
sleep 1
systemctl is-active --quiet "$unit"
systemctl enable "$unit" >/dev/null
committed=1
case "$previous" in
    "$base"/release.????????) [ -d "$previous" ] && rm -rf "$previous" || true ;;
esac
