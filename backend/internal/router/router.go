package router

import (
	"net/http"
	"strings"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/config"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/assets"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/core"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/dashboard"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/maintenance"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/storage"
)

func New(cfg config.Config, store *database.Store, objStorage *storage.Client) http.Handler {
	mux := http.NewServeMux()

	// Track 1 (Gifari — IT): Core Auth, RBAC, Audit Trail, Health, Object Storage
	coreHandler := core.NewHandler(store, objStorage)
	coreHandler.RegisterRoutes(mux)

	// Track 2 (Rainer — Teknik Industri): Modul 1 Dashboard, KPI, Cost & Reporting
	dashboardMux := http.NewServeMux()
	dashboard.NewHandler(store).RegisterRoutes(dashboardMux)
	mux.Handle("/api/v1/dashboard/", middleware.Authenticate(coreHandler.TokenManager())(dashboardMux))

	// Track 3 (Lovi — Teknik Elektro): Modul 2 Master Data Aset, Spesifikasi Mesin & Kartu Mesin
	assets.NewHandler(store, cfg.AssetRegistrationPreview).RegisterRoutes(mux)

	// Track 4 (Member #4 / Shared): Modul 3 Breakdown, PM, Inspection & Spare Part
	maintenanceMux := http.NewServeMux()
	maintenanceHandler := maintenance.NewHandler(store)
	maintenanceHandler.RegisterRoutes(maintenanceMux)
	idempotentMaintenance := middleware.Idempotency(coreHandler.IdempotencyStore())(maintenanceMux)
	verificationRoles := middleware.RequireRolesWithAudit(coreHandler.AuditStore(),
		domain.RoleSupervisor, domain.RoleManager, domain.RoleAdministrator)
	maintenanceRoutes := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		var target http.Handler = idempotentMaintenance
		// Photo uploads have a larger multipart body and are not covered by JSON replay.
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			target = maintenanceMux
		}
		isWorkOrder := len(parts) >= 4 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "work-orders"
		isInspectionReading := len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "inspections" && parts[4] == "readings"
		if len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "pm-schedules" && (parts[4] == "start" || parts[4] == "reschedule") {
			maintenanceHandler.RequirePMScheduleScope(coreHandler.AuditStore(), target).ServeHTTP(w, r)
			return
		}
		if isWorkOrder || isInspectionReading {
			verification := isWorkOrder && r.Method == http.MethodPost && len(parts) == 5 && (parts[4] == "verify" || parts[4] == "close")
			scoped := maintenanceHandler.RequireWorkOrderScope(coreHandler.AuditStore(), verification, target)
			if verification {
				scoped = verificationRoles(scoped)
			}
			scoped.ServeHTTP(w, r)
			return
		}
		target.ServeHTTP(w, r)
	})
	protectedMaintenance := middleware.Authenticate(coreHandler.TokenManager())(maintenanceRoutes)
	for _, prefix := range []string{"breakdowns", "work-orders", "spare-parts", "pm-plans", "pm-schedules", "inspections"} {
		mux.Handle("/api/v1/"+prefix, protectedMaintenance)
		mux.Handle("/api/v1/"+prefix+"/", protectedMaintenance)
	}

	handler := middleware.AuditRequestLogger(mux)
	handler = middleware.CORS(cfg.CORSAllowedOrigins, handler)
	return handler
}
