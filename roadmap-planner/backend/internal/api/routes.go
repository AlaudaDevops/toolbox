/*
Copyright 2024 The AlaudaDevops Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/api/handlers"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/api/middleware"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/config"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/contributions"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/metrics"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/storage"
	"github.com/gin-gonic/gin"
)

// NewRouter creates a new Gin router with all routes configured
func NewRouter(cfg *config.Config) *gin.Engine {
	router := gin.New()

	// Add middleware
	router.Use(gin.Recovery())
	router.Use(middleware.LoggingMiddleware())
	router.Use(middleware.CORSMiddleware(cfg))

	// Create handlers
	authHandler := handlers.NewAuthHandler()
	roadmapHandler := handlers.NewRoadmapHandler(cfg)
	projectsHandler := handlers.NewProjectsHandler(cfg)

	// Health check endpoint (no auth required)
	router.GET("/health", roadmapHandler.Health)

	// API routes
	api := router.Group("/api")
	{
		// Authentication routes (no auth middleware)
		auth := api.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/logout", authHandler.Logout)
			auth.GET("/status", authHandler.Status)
		}

		// Protected routes (require authentication)
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware())
		{
			// Projects routes (keep for future use)
			protected.GET("/projects", projectsHandler.ListProjects)

			// Roadmap routes
			protected.GET("/basic", roadmapHandler.GetBasicData)

			// Filtering APIs
			protected.GET("/milestones", roadmapHandler.GetMilestones)
			protected.GET("/epics", roadmapHandler.GetEpics)

			// Read-only epic kanban: epics by status with their child issues
			protected.GET("/epic-board", roadmapHandler.GetEpicBoard)

			// Milestone routes
			protected.POST("/milestones", roadmapHandler.CreateMilestone)
			protected.PUT("/milestones/:id", roadmapHandler.UpdateMilestone)

			// Epic routes
			protected.POST("/epics", roadmapHandler.CreateEpic)
			protected.PUT("/epics/:id", roadmapHandler.UpdateEpic)
			protected.PUT("/epics/:id/milestone", roadmapHandler.UpdateEpicMilestone)

			// Component routes
			protected.GET("/components/:name/versions", roadmapHandler.GetComponentVersions)

			// User routes
			protected.GET("/users/assignable", roadmapHandler.GetAssignableUsers)
		}
	}

	// Serve static files from embedded frontend (production) or filesystem (development)
	staticPath := cfg.Server.StaticFilesPath
	if staticPath == "" {
		staticPath = "../frontend/build" // Default path for development
	}

	// Check if static files directory exists
	if _, err := os.Stat(staticPath); err == nil {
		// Serve hashed static asset bundles. Vite outputs to `assets/`;
		// CRA used `static/`. Register both so a Dockerfile that switches
		// build tools doesn't need a backend change.
		router.Static("/assets", filepath.Join(staticPath, "assets"))
		router.Static("/static", filepath.Join(staticPath, "static"))

		// Top-level static files
		router.StaticFile("/manifest.json", filepath.Join(staticPath, "manifest.json"))
		router.StaticFile("/asset-manifest.json", filepath.Join(staticPath, "asset-manifest.json"))
		if _, err := os.Stat(filepath.Join(staticPath, "favicon.ico")); err == nil {
			router.StaticFile("/favicon.ico", filepath.Join(staticPath, "favicon.ico"))
		}

		// SPA fallback. Returns the HTML shell for page-like requests so
		// react-router (or similar) can take over. Returns 404 for missing
		// API routes and missing asset-shaped requests (anything with a
		// file extension) instead of silently serving HTML — that was
		// masking the missing /assets/* route in v2.
		router.NoRoute(func(c *gin.Context) {
			p := c.Request.URL.Path
			if strings.HasPrefix(p, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
				return
			}
			if filepath.Ext(p) != "" {
				c.Status(http.StatusNotFound)
				return
			}
			c.File(filepath.Join(staticPath, "index.html"))
		})
	}

	return router
}

// AddContributionsRoutes mounts the team-analytics REST surface on an
// existing router. Wired in main.go when storage.enabled is true.
//
// Endpoints (all behind AuthMiddleware so the same Jira credentials gate
// access as the rest of the app — we deliberately do not expose member
// metrics anonymously):
//
//	GET   /api/contributions/members         — directory of members
//	GET   /api/contributions/team            — team-overview rollups
//	GET   /api/contributions/members/:id     — single member detail (+ components, sprint)
//	PATCH /api/contributions/members/:id     — update editable identity fields
//	GET   /api/contributions/network         — review-network density panel
//	GET   /api/contributions/pillars         — pillar throughput stack
//	GET   /api/contributions/status          — last-sync timestamps
func AddContributionsRoutes(router *gin.Engine, store storage.Store, service *contributions.Service, aggregator *contributions.Aggregator, allowlist contributions.Allowlist) {
	if store == nil || service == nil {
		return
	}
	h := handlers.NewContributionsHandler(store, service, aggregator)
	h.SetAllowlist(allowlist)
	api := router.Group("/api")
	g := api.Group("/contributions")
	g.Use(middleware.AuthMiddleware())
	{
		g.GET("/members", h.ListMembers)
		g.GET("/team", h.TeamOverview)
		g.GET("/members/:id", h.MemberDetail)
		g.PATCH("/members/:id", h.UpdateMember)
		g.GET("/network", h.NetworkDensity)
		g.GET("/pillars", h.PillarThroughput)
		g.GET("/status", h.CollectorStatus)
	}
}

// AddMetricsRoutes adds metrics-related routes to an existing router
func AddMetricsRoutes(router *gin.Engine, cfg *config.Config, metricsService *metrics.Service) {
	if metricsService == nil {
		return
	}

	metricsHandler := handlers.NewMetricsHandler(cfg, metricsService)

	// Protected metrics routes (require authentication)
	api := router.Group("/api")
	metricsGroup := api.Group("/metrics")
	metricsGroup.Use(middleware.AuthMiddleware())
	{
		metricsGroup.GET("", metricsHandler.ListMetrics)
		metricsGroup.GET("/summary", metricsHandler.GetSummary)
		metricsGroup.GET("/status", metricsHandler.GetCollectorStatus)
		metricsGroup.GET("/:name", metricsHandler.GetMetric)
	}
}
