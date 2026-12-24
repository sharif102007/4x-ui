package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/sharif102007/4x-ui/v2/database"
)

func DuringRestore(c *gin.Context) {
	if !database.RestoreGate.TryRLock() {
		c.AbortWithStatus(503)
		return
	}
	defer database.RestoreGate.RUnlock()
	c.Next()
}
