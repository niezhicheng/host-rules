package hostrule

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"hostrules/server/global"
	hostruleReq "hostrules/server/model/hostrule/request"

	"golang.org/x/crypto/ssh"
	wire "hostrules/pkg/hostrule"
)

var (
	ErrAgentBinary     = errors.New("控制面尚未配置对应平台的 Agent 二进制")
	ErrInstallBusy     = errors.New("安装任务正在执行，请稍后重试")
	ErrFingerprint     = errors.New("目标主机的 SSH 密钥与已记录的不一致，密码未发送")
	ErrSSHHostKeyStore = errors.New("无法保存目标主机的 SSH 密钥")
)

var (
	networkInterfacePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}$`)
	sshUserPattern          = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`)
	fingerprintPattern      = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	hostPattern             = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)
	cgroupPattern           = regexp.MustCompile(`^/sys/fs/cgroup(?:/[a-zA-Z0-9_.@-]+)*$`)
)

//go:embed install_linux.sh
var linuxInstallScript string

const linuxUnit = `[Unit]
Description=Host Rules Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/opt/hostrule-agent/current/agent.env
ExecStart=/opt/hostrule-agent/current/host-agent -id ${HOSTRULE_AGENT_ID} -server ${HOSTRULE_SERVER} -mode ${HOSTRULE_MODE} -cgroup ${HOSTRULE_CGROUP}
Restart=on-failure
RestartSec=5s

[Install]
WantedBy=multi-user.target
`

var deploy = struct {
	caPEM   []byte
	running chan struct{} // at most three SSH installs at once
	active  sync.Map      // agent IDs with an install in progress
}{running: make(chan struct{}, 3)}

type DeployService struct{}

// LoadAgentCA reads the CA bundle installed on agents so they can verify the control plane.
func (s *DeployService) LoadAgentCA(file string) error {
	if file == "" {
		return nil
	}
	pem, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if len(pem) > 64<<10 || !x509.NewCertPool().AppendCertsFromPEM(pem) {
		return errors.New("agent.ca 不是有效的 PEM 证书")
	}
	deploy.caPEM = pem
	return nil
}

func (s *DeployService) AgentCertificate() string {
	return base64.StdEncoding.EncodeToString(deploy.caPEM)
}

// ReserveHost serializes installation for one registered host.
func (s *DeployService) ReserveHost(agentID string) (func(), bool) {
	if _, busy := deploy.active.LoadOrStore(agentID, struct{}{}); busy {
		return nil, false
	}
	return func() { deploy.active.Delete(agentID) }, true
}

func (s *DeployService) WindowsBinary() (string, error) {
	return agentBinary("host-agent-windows-amd64.exe")
}

func NormalizeServerURL(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || !validHost(u.Hostname()) || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("请输入 Agent 可以访问的 HTTPS 控制面地址")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", errors.New("控制面端口无效")
		}
	}
	u.Path, u.RawPath = "", ""
	return u.String(), nil
}

func validHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" || hostPattern.MatchString(host)
}

func validateInstall(i hostruleReq.InstallLinux) (hostruleReq.InstallLinux, error) {
	if !wire.ValidAgentID(i.AgentID) || !sshUserPattern.MatchString(i.User) ||
		!validHost(i.Host) || i.Port == 0 || (i.Fingerprint != "" && !fingerprintPattern.MatchString(i.Fingerprint)) {
		return i, errors.New("请检查主机地址、SSH 端口、账号和安装参数")
	}
	if i.Mode == "" {
		i.Mode = "enforce"
	}
	if i.Mode != "preview" && i.Mode != "enforce" {
		return i, errors.New("执行模式无效")
	}
	if i.Cgroup != "" && (!cgroupPattern.MatchString(i.Cgroup) || path.Clean(i.Cgroup) != i.Cgroup) {
		return i, errors.New("请填写有效的 /sys/fs/cgroup 路径")
	}
	if i.XDPInterface != "" && !networkInterfacePattern.MatchString(i.XDPInterface) {
		return i, errors.New("请输入有效的 Linux 入站网卡名")
	}
	if ip, err := netip.ParseAddr(i.Host); err == nil {
		i.Host = ip.Unmap().String()
	} else {
		i.Host = strings.ToLower(strings.TrimSuffix(i.Host, "."))
	}
	server, err := NormalizeServerURL(i.Server)
	i.Server = server
	return i, err
}

func agentBinary(name string) (string, error) {
	dir := global.GVA_CONFIG.Agent.BinDir
	if dir == "" {
		return "", ErrAgentBinary
	}
	file := filepath.Join(dir, name)
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 32<<20 {
		return "", ErrAgentBinary
	}
	return file, nil
}

// InstallLinux installs the agent over SSH and writes the host client certificate.
func (s *DeployService) InstallLinux(ctx context.Context, input hostruleReq.InstallLinux) error {
	input, err := validateInstall(input)
	if err != nil {
		return err
	}
	if _, x64Err := agentBinary("host-agent-linux-amd64"); x64Err != nil {
		if _, armErr := agentBinary("host-agent-linux-arm64"); armErr != nil {
			return ErrAgentBinary
		}
	}
	select {
	case deploy.running <- struct{}{}:
		defer func() { <-deploy.running }()
	default:
		return ErrInstallBusy
	}
	ctx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	client, err := connectSSH(ctx, input, trustSSHHostKey)
	if err != nil {
		return err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()

	preflight := `set -eu
test "$(id -u)" = 0 || { echo "需要 root 或可无交互使用 sudo 的账号" >&2; exit 1; }
test "$(uname -s)" = Linux || { echo "目标主机不是 Linux" >&2; exit 1; }
command -v flock >/dev/null && command -v tar >/dev/null || { echo "目标主机需要 flock 和 tar" >&2; exit 1; }
systemctl show --property=Version >/dev/null 2>&1 || { echo "目标主机未运行 systemd" >&2; exit 1; }
if [ -n "$2" ]; then
    test -d "$2" && test "$(stat -fc %T "$2")" = cgroup2fs || { echo "连接记录采集需要 cgroup v2，请检查目标主机的 cgroup 路径" >&2; exit 1; }
fi
if [ -n "$3" ]; then
    test "$3" != lo && test -d "/sys/class/net/$3" || { echo "目标主机没有可用的 XDP 入站网卡" >&2; exit 1; }
fi
uname -m
if [ -z "$2" ] && [ "$(stat -fc %T /sys/fs/cgroup 2>/dev/null)" = cgroup2fs ]; then
    printf 'scope=/sys/fs/cgroup\n'
fi
if [ "$1" = enforce ] && [ -z "$3" ] && command -v ip >/dev/null; then
    routes=$(ip route show default 2>/dev/null || true)
    if [ -z "$routes" ]; then
        routes=$(ip -6 route show default 2>/dev/null || true)
    fi
    iface=$(printf '%s\n' "$routes" | awk '{for (i=1; i<NF; i++) if ($i=="dev") {print $(i+1); exit}}')
    if [ -n "$iface" ] && [ "$iface" != lo ] && [ -d "/sys/class/net/$iface" ]; then
        printf 'interface=%s\n' "$iface"
    fi
fi
`
	output, err := remoteCommand(ctx, client, input.User, preflight, []string{input.Mode, input.Cgroup, input.XDPInterface}, nil)
	if err != nil {
		return fmt.Errorf("安装预检失败：%w", err)
	}
	machine, options, _ := strings.Cut(strings.TrimSpace(output), "\n")
	for line := range strings.SplitSeq(options, "\n") {
		name, value, _ := strings.Cut(line, "=")
		switch name {
		case "scope":
			if input.Cgroup == "" && value == "/sys/fs/cgroup" {
				input.Cgroup = value
			}
		case "interface":
			if input.Mode == "enforce" && input.XDPInterface == "" &&
				value != "lo" && networkInterfacePattern.MatchString(value) {
				input.XDPInterface = value
			}
		}
	}
	var arch string
	switch machine {
	case "x86_64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	default:
		return errors.New("仅支持 Linux x86_64 和 arm64 主机")
	}
	file, err := agentBinary("host-agent-linux-" + arch)
	if err != nil {
		return err
	}
	identity, err := (&HostService{}).IssueHostIdentity(input.AgentID)
	if err != nil {
		return err
	}
	payload, err := linuxPayload(input, file, deploy.caPEM, identity.Certificate, identity.Key)
	if err != nil {
		return err
	}
	if _, err := remoteCommand(ctx, client, input.User, linuxInstallScript, []string{input.AgentID}, payload); err != nil {
		return fmt.Errorf("远程安装失败：%w", err)
	}
	return nil
}

func connectSSH(ctx context.Context, input hostruleReq.InstallLinux, trustHostKey func(string, string) error) (*ssh.Client, error) {
	addr := net.JoinHostPort(input.Host, strconv.Itoa(int(input.Port)))
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, errors.New("无法连接目标 SSH 端口")
	}
	// Stop reads even when the peer stalls during key exchange or authentication.
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	config := &ssh.ClientConfig{
		User: input.User,
		Auth: []ssh.AuthMethod{ssh.Password(input.Password)},
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
			ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fingerprint := ssh.FingerprintSHA256(key)
			if input.Fingerprint != "" && fingerprint != input.Fingerprint {
				return ErrFingerprint
			}
			return trustHostKey(addr, fingerprint)
		},
	}
	session, channels, requests, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		conn.Close()
		for _, keyErr := range []error{ErrFingerprint, ErrSSHHostKeyStore} {
			if errors.Is(err, keyErr) {
				return nil, keyErr
			}
		}
		return nil, errors.New("SSH 登录失败，请检查账号、密码和主机的密码认证设置")
	}
	conn.SetDeadline(time.Time{})
	return ssh.NewClient(session, channels, requests), nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

type limitedOutput struct{ buf bytes.Buffer }

func (b *limitedOutput) String() string { return b.buf.String() }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if remaining := 1024 - b.buf.Len(); remaining > 0 {
		b.buf.Write(p[:min(remaining, len(p))])
	}
	return len(p), nil
}

func remoteCommand(ctx context.Context, client *ssh.Client, user, script string, args []string, payload io.Reader) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", errors.New("无法打开 SSH 会话")
	}
	defer session.Close()
	var stdout, stderr limitedOutput
	session.Stdout, session.Stderr, session.Stdin = &stdout, &stderr, payload
	command := "/bin/sh -c " + shellQuote(script) + " hostrule-installer"
	if user != "root" {
		command = "sudo -n -- " + command
	}
	for _, arg := range args {
		command += " " + shellQuote(arg)
	}
	if err := session.Run(command); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("安装超时或已取消")
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = "目标命令执行失败"
		}
		return "", errors.New(message)
	}
	return stdout.String(), nil
}

func linuxPayload(input hostruleReq.InstallLinux, file string, caPEM []byte, certPEM, keyPEM string) (io.Reader, error) {
	bin, err := os.Open(file)
	if err != nil {
		return nil, ErrAgentBinary
	}
	defer bin.Close()
	info, err := bin.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return nil, ErrAgentBinary
	}
	var data bytes.Buffer
	archive := tar.NewWriter(&data)
	env := fmt.Sprintf("HOSTRULE_AGENT_ID=%s\nHOSTRULE_SERVER=%s\nHOSTRULE_MODE=%s\nHOSTRULE_CGROUP=%s\nHOSTRULE_XDP_IFACE=%s\nHOSTRULE_AGENT_CERT_FILE=/opt/hostrule-agent/current/agent.crt\nHOSTRULE_AGENT_KEY_FILE=/opt/hostrule-agent/current/agent.key\n",
		input.AgentID, input.Server, input.Mode, input.Cgroup, input.XDPInterface)
	if len(caPEM) != 0 {
		env += "HOSTRULE_AGENT_CA_FILE=/opt/hostrule-agent/current/control-ca.pem\n"
	}
	type archiveFile struct {
		name    string
		size    int64
		content io.Reader
	}
	files := []archiveFile{
		{"host-agent", info.Size(), bin},
		{"agent.env", int64(len(env)), strings.NewReader(env)},
		{"hostrule-agent.service", int64(len(linuxUnit)), strings.NewReader(linuxUnit)},
		{"agent.crt", int64(len(certPEM)), strings.NewReader(certPEM)},
		{"agent.key", int64(len(keyPEM)), strings.NewReader(keyPEM)},
	}
	if len(caPEM) != 0 {
		files = append(files, archiveFile{"control-ca.pem", int64(len(caPEM)), bytes.NewReader(caPEM)})
	}
	for _, f := range files {
		if err := archive.WriteHeader(&tar.Header{Name: f.name, Mode: 0600, Size: f.size}); err != nil {
			return nil, err
		}
		if _, err := io.CopyN(archive, f.content, f.size); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return &data, nil
}
