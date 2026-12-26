package initialize

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"hostrules/server/global"
	"hostrules/server/middleware"
	"hostrules/server/router"

	"github.com/gin-gonic/gin"
)

// Routers registers the API under /api and, when system.web-dir is set, serves the admin UI.
func Routers() *gin.Engine {
	Router := gin.New()
	Router.SetTrustedProxies(nil)
	Router.Use(gin.Logger(), gin.Recovery())

	systemRouter := router.RouterGroupApp.System
	hostruleRouter := router.RouterGroupApp.Hostrule

	PublicGroup := Router.Group("/api", middleware.LimitBody())
	PrivateGroup := Router.Group("/api", middleware.LimitBody(), middleware.AdminAuth())
	{
		systemRouter.InitBaseRouter(PublicGroup)
	}
	{
		systemRouter.InitUserRouter(PrivateGroup)
		systemRouter.InitDatabaseRouter(PrivateGroup)
		hostruleRouter.InitProjectGroupRouter(PrivateGroup)
		hostruleRouter.InitHostRouter(PrivateGroup, PublicGroup)
		hostruleRouter.InitSecurityGroupRouter(PrivateGroup)
		hostruleRouter.InitSecurityRuleRouter(PrivateGroup)
		hostruleRouter.InitHostRuleRouter(PrivateGroup)
		hostruleRouter.InitProtectionRouter(PrivateGroup)
		hostruleRouter.InitFlowRouter(PrivateGroup)
		hostruleRouter.InitAuditRouter(PrivateGroup)
	}
	if webDir := global.GVA_CONFIG.System.WebDir; webDir != "" {
		Router.NoRoute(spaHandler(webDir))
	}
	return Router
}

// spaHandler serves built files and falls back to index.html for client-side routes.
func spaHandler(webDir string) gin.HandlerFunc {
	spa := os.DirFS(webDir)
	files := http.FileServerFS(spa)
	return func(c *gin.Context) {
		urlPath := c.Request.URL.Path
		file := strings.TrimPrefix(urlPath, "/")
		if (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) ||
			urlPath == "/api" || strings.HasPrefix(urlPath, "/api/") {
			c.Status(http.StatusNotFound)
			return
		}
		if info, err := fs.Stat(spa, file); err == nil && info.Mode().IsRegular() {
			c.Status(http.StatusOK)
			files.ServeHTTP(c.Writer, c.Request)
			return
		}
		if path.Ext(file) != "" {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Status(http.StatusOK)
		http.ServeFileFS(c.Writer, c.Request, spa, "index.html")
	}
}
