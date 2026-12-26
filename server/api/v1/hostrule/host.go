package hostrule

import (
	"encoding/base64"
	"errors"
	"net"
	"strings"

	"hostrules/server/global"
	"hostrules/server/model/common/request"
	"hostrules/server/model/common/response"
	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"
	hostruleService "hostrules/server/service/hostrule"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type HostApi struct{}

// RegisterHost 注册主机。客户端证书在安装时签发
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.RegisterHost  true  "Agent ID, 项目组ID, 平台"
// @Success   200   {object}  response.Response{data=hostruleRes.Enrollment,msg=string}  "注册成功"
// @Router    /host/registerHost [post]
func (a *HostApi) RegisterHost(c *gin.Context) {
	var r hostruleReq.RegisterHost
	if err := c.ShouldBindJSON(&r); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	enrollment, err := hostService.RegisterHost(r)
	if err != nil {
		global.GVA_LOG.Error("注册失败!", zap.Error(err))
		response.FailWithMessage("注册失败:"+err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithDetailed(enrollment, "注册成功", c)
}

// MoveHost 把主机移到其他项目组，项目组ID为0表示默认分组
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.MoveHost  true  "主机ID, 项目组ID"
// @Success   200   {object}  response.Response{msg=string}  "移动成功"
// @Router    /host/moveHost [put]
func (a *HostApi) MoveHost(c *gin.Context) {
	var r hostruleReq.MoveHost
	if err := c.ShouldBindJSON(&r); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := hostService.MoveHost(r); err != nil {
		global.GVA_LOG.Error("移动失败!", zap.Error(err))
		response.FailWithMessage("移动失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("移动成功", c)
}

// SetHostSecurityGroups 设置主机加入的安全组，空列表表示停止过滤
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.SetHostSecurityGroups  true  "主机ID, 安全组ID列表"
// @Success   200   {object}  response.Response{msg=string}  "设置成功"
// @Router    /host/setHostSecurityGroups [put]
func (a *HostApi) SetHostSecurityGroups(c *gin.Context) {
	var r hostruleReq.SetHostSecurityGroups
	if err := c.ShouldBindJSON(&r); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := hostService.SetHostSecurityGroups(r); err != nil {
		global.GVA_LOG.Error("设置失败!", zap.Error(err))
		response.FailWithMessage("设置失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("设置成功", c)
}

// FindHost 用id查询主机及其最近状态
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  query     request.GetById  true  "主机ID"
// @Success   200   {object}  response.Response{data=hostruleRes.HostResponse,msg=string}  "查询成功"
// @Router    /host/findHost [get]
func (a *HostApi) FindHost(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	host, err := hostService.FindHost(req.Uint())
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(host, c)
}

// GetHostList 分页获取主机列表
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.HostSearch  true  "页码, 每页大小, 关键字, 项目组ID, 安全组ID"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "获取成功"
// @Router    /host/getHostList [get]
func (a *HostApi) GetHostList(c *gin.Context) {
	var pageInfo hostruleReq.HostSearch
	if err := c.ShouldBindQuery(&pageInfo); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	pageInfo.Normalize()
	list, total, err := hostService.GetHostInfoList(pageInfo)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
}

// InstallLinux 通过 SSH 安装 Linux Agent，失败时撤销尚未连接过的注册
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.InstallLinux  true  "注册信息和 SSH 登录信息"
// @Success   200   {object}  response.Response{msg=string}  "安装成功"
// @Router    /host/installLinux [post]
func (a *HostApi) InstallLinux(c *gin.Context) {
	// Local development and HTTPS proxies on this host can reach the loopback listener.
	remote, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
	if c.Request.TLS == nil && !net.ParseIP(remote).IsLoopback() {
		response.FailWithMessage("SSH 密码只能通过 HTTPS 或本地控制台提交", c)
		return
	}
	var r hostruleReq.InstallLinux
	if err := c.ShouldBindJSON(&r); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	release, acquired := deployService.ReserveHost(r.AgentID)
	if !acquired {
		response.FailWithMessage(hostruleService.ErrInstallBusy.Error(), c)
		return
	}
	defer release()
	if hostService.HostPlatform(r.AgentID) != "linux" {
		response.FailWithMessage("Linux 主机注册信息无效", c)
		return
	}
	c.Header("Cache-Control", "no-store")
	if err := deployService.InstallLinux(c.Request.Context(), r); err != nil {
		if !errors.Is(err, hostruleService.ErrInstallBusy) {
			_ = hostService.DiscardEnrollment(r.AgentID)
		}
		message := strings.ReplaceAll(err.Error(), r.Password, "[已隐藏]")
		global.GVA_LOG.Warn("安装失败", zap.String("agentId", r.AgentID), zap.String("error", message))
		response.FailWithMessage(message, c)
		return
	}
	response.OkWithMessage("安装成功", c)
}

// IssueHostIdentity 为已注册主机签发客户端证书，私钥只返回这一次
// @Tags      Host
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.IssueHostIdentity  true  "Agent ID"
// @Success   200   {object}  response.Response{data=hostruleRes.HostIdentity,msg=string}  "签发成功"
// @Router    /host/issueHostIdentity [post]
func (a *HostApi) IssueHostIdentity(c *gin.Context) {
	var r hostruleReq.IssueHostIdentity
	if err := c.ShouldBindJSON(&r); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if hostService.HostPlatform(r.AgentID) != "windows" {
		response.FailWithMessage("只有 Windows 主机通过此接口领取证书", c)
		return
	}
	identity, err := hostService.IssueHostIdentity(r.AgentID)
	if err != nil {
		global.GVA_LOG.Error("签发主机证书失败!", zap.Error(err))
		response.FailWithMessage("签发失败:"+err.Error(), c)
		return
	}
	identity.Certificate = base64.StdEncoding.EncodeToString([]byte(identity.Certificate))
	identity.Key = base64.StdEncoding.EncodeToString([]byte(identity.Key))
	identity.CA = deployService.AgentCertificate()
	c.Header("Cache-Control", "no-store")
	response.OkWithData(identity, c)
}

// GetAgentCertificate 获取下发给 Agent 的控制面 CA 证书
// @Tags      Host
// @Security  ApiKeyAuth
// @Success   200   {object}  response.Response{data=hostruleRes.AgentCertificate,msg=string}  "获取成功"
// @Router    /host/getAgentCertificate [get]
func (a *HostApi) GetAgentCertificate(c *gin.Context) {
	response.OkWithData(hostruleRes.AgentCertificate{CA: deployService.AgentCertificate()}, c)
}

// DownloadWindows Windows Agent 使用主机客户端证书下载自身二进制
// @Tags      Host
// @Param     X-Agent-ID  header  string  false  "Agent ID，须与证书一致"
// @Router    /agent/downloadWindows [get]
func (a *HostApi) DownloadWindows(c *gin.Context) {
	if hostService.HostPlatform(c.GetString("agentId")) != "windows" {
		response.FailWithMessage("此主机的注册平台不是 Windows", c)
		return
	}
	file, err := deployService.WindowsBinary()
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.FileAttachment(file, "host-agent-windows-amd64.exe")
}
