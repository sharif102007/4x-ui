package controller

import (
	"fmt"
	"github.com/sharif102007/4x-ui/v2/database"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/sharif102007/4x-ui/v2/web/global"
	"github.com/sharif102007/4x-ui/v2/web/service"

	"github.com/gin-gonic/gin"
)

var filenameRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-.]+$`)

type ServerController struct {
	BaseController

	serverService service.ServerService

	mu                sync.Mutex
	refreshing        bool
	lastStatus        *service.Status
	lastGetStatusTime time.Time

	versionMu           sync.Mutex
	lastVersions        []string
	lastGetVersionsTime time.Time
}

func NewServerController(g *gin.RouterGroup) *ServerController {
	a := &ServerController{}
	a.initRouter(g)
	a.startTask()
	return a
}

func (a *ServerController) initRouter(g *gin.RouterGroup) {
	g = g.Group("/server")

	g.Use(a.checkLogin)
	g.POST("/status", a.status)
	g.POST("/getXrayVersion", a.getXrayVersion)
	g.POST("/stopXrayService", a.stopXrayService)
	g.POST("/restartXrayService", a.restartXrayService)
	g.POST("/installXray/:version", a.installXray)
	g.POST("/logs/:count", a.getLogs)
	g.POST("/getConfigJson", a.getConfigJson)
	g.GET("/getDb", a.getDb)
	g.POST("/importDB", a.importDB)
	g.POST("/getNewX25519Cert", a.getNewX25519Cert)
}

func (a *ServerController) startTask() {
	global.GetWebServer().GetCron().AddFunc("@every 2s", func() {
		a.refreshStatus(false)
	})
}

// Never hold the snapshot lock while reading system statistics.
func (a *ServerController) refreshStatus(request bool) *service.Status {
	a.mu.Lock()
	last := a.lastStatus
	if request {
		a.lastGetStatusTime = time.Now()
	}
	if a.refreshing || time.Since(a.lastGetStatusTime) > 15*time.Second || (request && last != nil && time.Since(last.T) < 5*time.Second) {
		a.mu.Unlock()
		return last
	}
	a.refreshing = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.refreshing = false; a.mu.Unlock() }()
	result := a.serverService.GetStatus(last)
	a.mu.Lock()
	a.lastStatus = result
	a.mu.Unlock()
	return result
}

func (a *ServerController) status(c *gin.Context) {
	jsonObj(c, a.refreshStatus(true), nil)
}

func (a *ServerController) getXrayVersion(c *gin.Context) {
	if !a.versionMu.TryLock() {
		jsonMsg(c, "", fmt.Errorf("version lookup already running"))
		return
	}
	defer a.versionMu.Unlock()
	now := time.Now()
	if now.Sub(a.lastGetVersionsTime) <= time.Minute {
		jsonObj(c, a.lastVersions, nil)
		return
	}

	versions, err := a.serverService.GetXrayVersions()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "getVersion"), err)
		return
	}

	a.lastVersions = versions
	a.lastGetVersionsTime = time.Now()

	jsonObj(c, versions, nil)
}

func (a *ServerController) installXray(c *gin.Context) {
	version := c.Param("version")
	err := a.serverService.UpdateXray(version)
	jsonMsg(c, I18nWeb(c, "install")+" xray", err)
}

func (a *ServerController) stopXrayService(c *gin.Context) {
	a.mu.Lock()
	a.lastGetStatusTime = time.Now()
	a.mu.Unlock()
	err := a.serverService.StopXrayService()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonMsg(c, "Xray stopped", err)
}

func (a *ServerController) restartXrayService(c *gin.Context) {
	err := a.serverService.RestartXrayService()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonMsg(c, "Xray restarted", err)
}

func (a *ServerController) getLogs(c *gin.Context) {
	count := c.Param("count")
	level := c.PostForm("level")
	syslog := c.PostForm("syslog")
	logs := a.serverService.GetLogs(count, level, syslog)
	jsonObj(c, logs, nil)
}

func (a *ServerController) getConfigJson(c *gin.Context) {
	configJson, err := a.serverService.GetConfigJson()
	if err != nil {
		jsonMsg(c, "get config.json", err)
		return
	}
	jsonObj(c, configJson, nil)
}

func (a *ServerController) getDb(c *gin.Context) {
	file, cleanup, err := database.Snapshot()
	if err != nil {
		jsonMsg(c, "get Database", err)
		return
	}

	defer cleanup()
	filename := "x-ui.db"

	if !isValidFilename(filename) {
		c.AbortWithError(http.StatusBadRequest, fmt.Errorf("invalid filename"))
		return
	}

	// Set the headers for the response
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", "attachment; filename="+filename)

	// Write the file contents to the response
	http.ServeContent(c.Writer, c.Request, filename, time.Time{}, file)
}

func isValidFilename(filename string) bool {
	// Validate that the filename only contains allowed characters
	return filenameRegex.MatchString(filename)
}

func (a *ServerController) importDB(c *gin.Context) {
	// Get the file from the request body
	file, _, err := c.Request.FormFile("db")
	if err != nil {
		jsonMsg(c, "Error reading db file", err)
		return
	}
	defer file.Close()
	// Import it
	err = a.serverService.ImportDB(file)
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonObj(c, "Import DB", nil)
}

func (a *ServerController) getNewX25519Cert(c *gin.Context) {
	cert, err := a.serverService.GetNewX25519Cert()
	if err != nil {
		jsonMsg(c, "get x25519 certificate", err)
		return
	}
	jsonObj(c, cert, nil)
}
