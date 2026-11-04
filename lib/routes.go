package lib

import (
	"log"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (a *App) runServer() error {
	listenAddr, routePrefix := splitListenTarget(a.cfg.ListenAddr)
	if routePrefix != "" && !strings.HasPrefix(routePrefix, "/") {
		routePrefix = "/" + routePrefix
	}
	routePrefix = strings.TrimSuffix(routePrefix, "/")

	log.Printf("serving on %s%s", listenAddr, routePrefix)
	return a.newRouter(routePrefix).Run(listenAddr)
}

func (a *App) newRouter(routePrefix string) *gin.Engine {
	r := gin.New()
	r.Use(requestLogMiddleware())
	r.Use(gin.Recovery())
	r.Use(appCORSMiddleware())
	r.Use(appVersionMiddleware())

	var router gin.IRoutes = r
	if routePrefix != "" {
		router = r.Group(routePrefix)
	}

	router.POST("/sysbooking/login", a.handleSysbookingLogin)
	router.GET("/sysbooking/tokenvalid", a.handleSysbookingTokenValid)
	router.GET("/sysbooking/logout", a.handleSysbookingLogout)
	router.POST("/sysbooking/booking", a.handleSysbookingBookingCreate)
	router.PUT("/sysbooking/booking", a.handleSysbookingBookingUpdate)
	router.DELETE("/sysbooking/booking", a.handleSysbookingBookingDelete)
	router.PUT("/sysbooking/notification", a.handleSysbookingNotificationUpdate)
	router.GET("/sysbooking/queuelist", a.handleSysbookingQueueList)
	router.GET("/manifest.json", a.serveManifest)
	router.GET("/images/:file", a.serveImage)
	router.GET("/pic-proxy/*target", a.handlePicProxy)
	router.GET("/reverse-pic/*target", a.handleReversePic)

	return r
}

func requestLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		log.Printf("[http] -> %s %s remote=%s ua=%q", c.Request.Method, c.Request.URL.Path, c.ClientIP(), c.Request.UserAgent())
		c.Next()
		log.Printf("[http] <- %s %s status=%d dur=%s", c.Request.Method, firstNonEmpty(c.FullPath(), c.Request.URL.Path), c.Writer.Status(), time.Since(start))
	}
}

func splitListenTarget(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if i := strings.IndexByte(raw, '/'); i >= 0 {
		return raw[:i], raw[i:]
	}
	return raw, ""
}
