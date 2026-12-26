package hostrule

import (
	"archive/tar"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hostrules/server/config"
	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestLinuxInstallationVerifiesSSHAndSendsAgent(t *testing.T) {
	const password = "test-ssh-password"
	key, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}

	var attempts atomic.Int32
	serverConfig := &ssh.ServerConfig{
		PasswordCallback: func(info ssh.ConnMetadata, received []byte) (*ssh.Permissions, error) {
			attempts.Add(1)
			if info.User() != "root" || string(received) != password {
				return nil, errors.New("invalid credentials")
			}
			return nil, nil
		},
	}
	serverConfig.AddHostKey(signer)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	payload := make(chan map[string]string, 1)
	go serveInstaller(t, listener, serverConfig, payload)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "host-agent-linux-amd64"), []byte("test binary"), 0600); err != nil {
		t.Fatal(err)
	}
	global.GVA_LOG = zap.NewNop()
	global.GVA_CONFIG = config.Server{Agent: config.Agent{BinDir: dir}}
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "hostrules.db")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&hostrule.SSHHostKey{}, &hostrule.Host{}); err != nil {
		t.Fatal(err)
	}
	global.GVA_DB = db
	writeIdentityCA(t)
	if err := db.Create(&hostrule.Host{AgentID: "test-host", Platform: "linux"}).Error; err != nil {
		t.Fatal(err)
	}

	var deployService DeployService
	input := hostruleReq.InstallLinux{
		AgentID: "test-host",
		Host:    "127.0.0.1", Port: uint16(listener.Addr().(*net.TCPAddr).Port),
		User: "root", Password: password, Fingerprint: "SHA256:" + strings.Repeat("a", 43),
		Server: "https://policy.example.com",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := deployService.InstallLinux(ctx, input); !errors.Is(err, ErrFingerprint) {
		t.Fatalf("incorrect fingerprint: %v", err)
	}
	if attempts.Load() != 0 {
		t.Fatal("sent a password to a server with an unverified key")
	}
	input.Fingerprint = ""
	if err := deployService.InstallLinux(ctx, input); err != nil {
		t.Fatalf("install: %v", err)
	}
	select {
	case files := <-payload:
		if files["host-agent"] != "test binary" || files["hostrule-agent.service"] != linuxUnit ||
			!strings.Contains(files["agent.crt"], "BEGIN CERTIFICATE") ||
			!strings.Contains(files["agent.key"], "BEGIN PRIVATE KEY") ||
			!strings.Contains(files["agent.env"], "HOSTRULE_AGENT_CERT_FILE=/opt/hostrule-agent/current/agent.crt\n") ||
			!strings.Contains(files["agent.env"], "HOSTRULE_MODE=enforce\n") ||
			!strings.Contains(files["agent.env"], "HOSTRULE_CGROUP=/sys/fs/cgroup\n") ||
			!strings.Contains(files["agent.env"], "HOSTRULE_XDP_IFACE=eth0\n") ||
			strings.Contains(files["agent.env"], "HOSTRULE_AGENT_TOKEN") ||
			strings.Contains(files["agent.env"], password) {
			t.Fatal("installation archive contents invalid")
		}
	case <-ctx.Done():
		t.Fatal("received no installation archive")
	}
	address := listener.Addr().String()
	var pinned hostrule.SSHHostKey
	if err := db.Where("address = ?", address).First(&pinned).Error; err != nil || pinned.Fingerprint != ssh.FingerprintSHA256(pub) {
		t.Fatalf("wrong pinned host key: %+v %v", pinned, err)
	}
	if err := db.Model(&pinned).Update("fingerprint", "SHA256:"+strings.Repeat("b", 43)).Error; err != nil {
		t.Fatal(err)
	}
	attemptsBefore := attempts.Load()
	if err := deployService.InstallLinux(ctx, input); !errors.Is(err, ErrFingerprint) {
		t.Fatalf("changed SSH key: %v", err)
	}
	if attempts.Load() != attemptsBefore {
		t.Fatal("sent a password after the pinned SSH key changed")
	}
}

func serveInstaller(t *testing.T, listener net.Listener, config *ssh.ServerConfig, payload chan<- map[string]string) {
	t.Helper()
	for {
		transport, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer transport.Close()
			conn, requests, global, err := ssh.NewServerConn(transport, config)
			if err != nil {
				return // A fingerprint mismatch closes the transport before authentication.
			}
			defer conn.Close()
			go ssh.DiscardRequests(global)
			for request := range requests {
				if request.ChannelType() != "session" {
					request.Reject(ssh.UnknownChannelType, "session required")
					continue
				}
				channel, commands, err := request.Accept()
				if err != nil {
					return
				}
				handleInstallCommand(t, channel, commands, payload)
			}
		}()
	}
}

func handleInstallCommand(t *testing.T, channel ssh.Channel, commands <-chan *ssh.Request, payload chan<- map[string]string) {
	t.Helper()
	defer channel.Close()
	cmd := <-commands
	if cmd == nil {
		return
	}
	var exec struct{ Command string }
	if cmd.Type != "exec" || ssh.Unmarshal(cmd.Payload, &exec) != nil {
		cmd.Reply(false, nil)
		return
	}
	cmd.Reply(true, nil)
	var status uint32
	switch {
	case strings.Contains(exec.Command, "uname -m"):
		io.WriteString(channel, "x86_64\nscope=/sys/fs/cgroup\ninterface=eth0\n")
	case strings.Contains(exec.Command, "/opt/hostrule-agent"):
		files := make(map[string]string)
		archive := tar.NewReader(channel)
		for {
			header, err := archive.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("read installer tar: %v", err)
				status = 1
				break
			}
			content, err := io.ReadAll(archive)
			if err != nil {
				t.Errorf("read %s: %v", header.Name, err)
				status = 1
				break
			}
			files[header.Name] = string(content)
		}
		payload <- files
	default:
		status = 1
	}
	channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
}
