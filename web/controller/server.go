package controller

import (
	"fmt"
	"github.com/sharif102007/4x-ui/v2/database"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/sharif102007/4x-ui/v2/web/service"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

var filenameRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-.]+$`)

type ServerController struct {
	BaseController

	serverService service.ServerService

	sampleMu   sync.Mutex
	lastStatus atomic.Pointer[service.Status]

	versionMu           sync.Mutex
	lastVersions        []string
	lastGetVersionsTime time.Time
}

func NewServerController(g *gin.RouterGroup) *ServerController {
	a := &ServerController{}
	a.initRouter(g)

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

// Status samples are immutable. The first request after idle gets a fresh
// sample. During active polling, one refresh runs while readers use the last
// complete sample. No cron job or timer remains running after the tab closes.
func (a *ServerController) dashboardStatus() *service.Status {
	last := a.lastStatus.Load()
	if last != nil && time.Since(last.T) < 15*time.Second {
		if time.Since(last.T) >= 4*time.Second && a.sampleMu.TryLock() {
			if a.lastStatus.Load() == last {
				go func() {
					defer a.sampleMu.Unlock()
					a.lastStatus.Store(a.serverService.GetStatus(last))
				}()
			} else {
				a.sampleMu.Unlock()
			}
		}
		return last
	}
	a.sampleMu.Lock()
	defer a.sampleMu.Unlock()
	last = a.lastStatus.Load()
	if last == nil || time.Since(last.T) >= 15*time.Second {
		last = a.serverService.GetStatus(last)
		a.lastStatus.Store(last)
	}
	return last
}

func (a *ServerController) invalidateStatus() {
	a.sampleMu.Lock()
	a.lastStatus.Store(nil)
	a.sampleMu.Unlock()
}

func (a *ServerController) status(c *gin.Context) {
	jsonObj(c, a.dashboardStatus(), nil)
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
	a.invalidateStatus()
	jsonMsg(c, I18nWeb(c, "install")+" xray", err)
}

func (a *ServerController) stopXrayService(c *gin.Context) {
	err := a.serverService.StopXrayService()
	a.invalidateStatus()
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	jsonMsg(c, "Xray stopped", err)
}

func (a *ServerController) restartXrayService(c *gin.Context) {
	err := a.serverService.RestartXrayService()
	a.invalidateStatus()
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
