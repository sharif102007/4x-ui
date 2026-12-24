package sub

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
)

type SUBController struct {
	subPath        string
	subJsonPath    string
	subEncrypt     bool
	updateInterval string

	subService     *SubService
	subJsonService *SubJsonService
}

func NewSUBController(
	g *gin.RouterGroup,
	subPath string,
	jsonPath string,
	encrypt bool,
	showInfo bool,
	rModel string,
	update string,
	jsonFragment string,
	jsonNoise string,
	jsonMux string,
	jsonRules string,
) *SUBController {
	sub := NewSubService(showInfo, rModel)
	a := &SUBController{
		subPath:        subPath,
		subJsonPath:    jsonPath,
		subEncrypt:     encrypt,
		updateInterval: update,

		subService:     sub,
		subJsonService: NewSubJsonService(jsonFragment, jsonNoise, jsonMux, jsonRules, sub),
	}
	a.initRouter(g)
	return a
}

func (a *SUBController) initRouter(g *gin.RouterGroup) {
	gLink := g.Group(a.subPath)
	gJSON := g.Group(a.subJsonPath)

	gLink.GET(":subid", a.subs)
	gJSON.GET(":subid", a.subJsons)
}

func (a *SUBController) subs(c *gin.Context) {
	subID := c.Param("subid")
	scheme, host, hostWithPort, hostHeader := a.subService.ResolveRequest(c)
	subs, lastOnline, traffic, err := a.subService.GetSubs(subID, host)
	if err != nil {
		c.String(400, "Error!")
		return
	}

	// Match the v2.9.4 behaviour: browsers get an information page while
	// subscription clients keep receiving the machine-readable body. raw=1
	// is an explicit escape hatch for clients that send browser-like headers.
	accept := strings.ToLower(c.GetHeader("Accept"))
	forceRaw := c.Query("raw") == "1" || strings.EqualFold(c.Query("view"), "raw")
	wantsHTML := !forceRaw && (strings.Contains(accept, "text/html") || c.Query("html") == "1" || strings.EqualFold(c.Query("view"), "html"))
	if wantsHTML {
		subURL, subJSONURL := a.subService.BuildURLs(scheme, hostWithPort, a.subPath, a.subJsonPath, subID)
		page := a.subService.BuildPageData(subID, hostHeader, traffic, lastOnline, subs, subURL, subJSONURL)
		c.Header("Cache-Control", "no-store")
		c.HTML(200, "subpage.html", gin.H{
			"host":         page.Host,
			"sId":          page.SId,
			"enabled":      page.Enabled,
			"active":       page.Active,
			"download":     page.Download,
			"upload":       page.Upload,
			"total":        page.Total,
			"used":         page.Used,
			"remained":     page.Remained,
			"expire":       page.Expire,
			"lastOnline":   page.LastOnline,
			"downloadByte": page.DownloadByte,
			"uploadByte":   page.UploadByte,
			"totalByte":    page.TotalByte,
			"subUrl":       page.SubURL,
			"subJsonUrl":   page.SubJSONURL,
			"result":       page.Result,
		})
		return
	}

	if len(subs) == 0 {
		c.String(400, "No active configurations")
		return
	}
	var result strings.Builder
	for _, sub := range subs {
		result.WriteString(sub)
		result.WriteByte('\n')
	}

	header := fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", traffic.Up, traffic.Down, traffic.Total, traffic.ExpiryTime/1000)
	profileURL, _ := a.subService.BuildURLs(scheme, hostWithPort, a.subPath, a.subJsonPath, subID)
	c.Writer.Header().Set("Subscription-Userinfo", header)
	c.Writer.Header().Set("Profile-Update-Interval", a.updateInterval)
	c.Writer.Header().Set("Profile-Title", subID)
	if profileURL != "" {
		c.Writer.Header().Set("Profile-Web-Page-Url", profileURL)
	}
	c.Writer.Header().Set("Cache-Control", "no-store")
	c.Writer.Header().Set("Content-Type", "text/plain; charset=utf-8")

	if a.subEncrypt {
		c.String(200, base64.StdEncoding.EncodeToString([]byte(result.String())))
		return
	}
	c.String(200, result.String())
}

func (a *SUBController) subJsons(c *gin.Context) {
	subID := c.Param("subid")
	scheme, host, hostWithPort, _ := a.subService.ResolveRequest(c)
	jsonSub, header, err := a.subJsonService.GetJson(subID, host)
	if err != nil || len(jsonSub) == 0 {
		c.String(400, "Error!")
		return
	}

	profileURL, _ := a.subService.BuildURLs(scheme, hostWithPort, a.subPath, a.subJsonPath, subID)
	c.Writer.Header().Set("Subscription-Userinfo", header)
	c.Writer.Header().Set("Profile-Update-Interval", a.updateInterval)
	c.Writer.Header().Set("Profile-Title", subID)
	if profileURL != "" {
		c.Writer.Header().Set("Profile-Web-Page-Url", profileURL)
	}
	c.Writer.Header().Set("Cache-Control", "no-store")
	c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.String(200, jsonSub)
}
