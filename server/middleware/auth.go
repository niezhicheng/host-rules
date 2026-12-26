package middleware

import (
	"net"
	"net/http"
	"strings"

	"hostrules/server/model/common/response"
	"hostrules/server/service"

	"github.com/gin-gonic/gin"
)

var (
	userService = service.ServiceGroupApp.SystemServiceGroup.UserService
	hostService = service.ServiceGroupApp.HostruleServiceGroup.HostService
)

func BearerToken(c *gin.Context) string {
	token, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	return token
}

// AdminAuth requires a session token issued by /base/login.
func AdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !userService.ValidSession(BearerToken(c)) {
			response.NoAuth("未登录或登录已过期，请重新登录", c)
			return
		}
		c.Next()
	}
}

// AgentAuth requires the host client certificate. Loopback HTTP may use X-Agent-ID.
func AgentAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := requestAgentID(c)
		if !ok {
			response.NoAuth("主机凭据无效", c)
			return
		}
		c.Set("agentId", id)
		c.Next()
	}
}

func requestAgentID(c *gin.Context) (string, bool) {
	if c.Request.TLS != nil {
		if len(c.Request.TLS.PeerCertificates) == 0 {
			return "", false
		}
		id, ok := hostService.AuthenticateCertificate(c.Request.TLS.PeerCertificates[0])
		if !ok {
			return "", false
		}
		if claimed := c.GetHeader("X-Agent-ID"); claimed != "" && claimed != id {
			return "", false
		}
		return id, true
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return "", false
	}
	id := c.GetHeader("X-Agent-ID")
	return id, id != "" && hostService.Registered(id)
}

// LimitBody caps request bodies at 16 KiB.
func LimitBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		c.Next()
	}
}
