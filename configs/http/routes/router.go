package routes

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	middleware2 "sistema_venta_pasajes/configs/http/middleware"
	"sistema_venta_pasajes/pkg"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"gorm.io/gorm"

	asientohandler "sistema_venta_pasajes/internal/asiento/handler"
	authhandler "sistema_venta_pasajes/internal/auth/handler"
	conductorhandler "sistema_venta_pasajes/internal/conductor/handler"
	licenciahandler "sistema_venta_pasajes/internal/control_acceso/handler"
	licenciaservice "sistema_venta_pasajes/internal/control_acceso/service"
	empresahandler "sistema_venta_pasajes/internal/empresa/handler"
	encomiendahandler "sistema_venta_pasajes/internal/encomienda/handler"
	liquidacionhandler "sistema_venta_pasajes/internal/liquidacion/handler"
	pagohandler "sistema_venta_pasajes/internal/pago/handler"
	paradahandler "sistema_venta_pasajes/internal/parada/handler"
	pasajerohandler "sistema_venta_pasajes/internal/pasajero/handler"
	programacionhandler "sistema_venta_pasajes/internal/programacion/handler"
	proveedorsistemahandler "sistema_venta_pasajes/internal/proveedor/handler"
	proveedorsistemarepository "sistema_venta_pasajes/internal/proveedor/repository"
	proveedorsistemaservice "sistema_venta_pasajes/internal/proveedor/service"
	rutahandler "sistema_venta_pasajes/internal/ruta/handler"
	terminalhandler "sistema_venta_pasajes/internal/terminal/handler"
	tipovehiculohandler "sistema_venta_pasajes/internal/tipo_vehiculo/handler"
	tramohandler "sistema_venta_pasajes/internal/tramo/handler"
	usuariohandler "sistema_venta_pasajes/internal/usuario/handler"
	vehiculohandler "sistema_venta_pasajes/internal/vehiculo/handler"
	ventahandler "sistema_venta_pasajes/internal/venta/handler"
)

type AppHandler func(w http.ResponseWriter, r *http.Request) error

func NewRouter(db *gorm.DB, jwtSecret string, authDisabled ...bool) *mux.Router {
	router := mux.NewRouter()
	skipAuth := len(authDisabled) > 0 && authDisabled[0]

	// ── Middlewares globales ──────────────────────────────────────────────────
	router.Use(loggingMiddleware)
	router.Use(middleware2.RequestID)
	router.Use(middleware2.Recoverer)

	router.NotFoundHandler = adapt(func(w http.ResponseWriter, r *http.Request) error {
		return pkg.NotFound("route_not_found", "ruta no encontrada")
	})
	router.MethodNotAllowedHandler = adapt(func(w http.ResponseWriter, r *http.Request) error {
		return pkg.MethodNotAllowed("método HTTP no permitido para esta ruta")
	})

	// ── Health checks (públicos) ──────────────────────────────────────────────
	router.Handle("/health", adapt(healthHandler)).Methods("GET")
	router.Handle("/ready", adapt(readyHandler(db))).Methods("GET")

	// ── Rate limiters ─────────────────────────────────────────────────────────
	// Login: 5 intentos por minuto por IP (anti brute-force)
	loginLimiter := middleware2.NewRateLimiter(5.0/60.0, 5)
	// API general: 120 req/minuto por IP
	apiLimiter := middleware2.NewRateLimiter(120.0/60.0, 20)

	// ── Estado del sistema (siempre público) ──────────────────────────────────
	// El servicio de proveedor se usa como fuente del teléfono de contacto
	// real (tabla PROVEEDOR_SISTEMA) en los mensajes de control_acceso, en
	// vez de un valor hardcodeado.
	proveedorSvcParaLicencia := proveedorsistemaservice.NewService(proveedorsistemarepository.NewRepository(db))
	router.HandleFunc("/api/v1/control-acceso/status",
		func(w http.ResponseWriter, r *http.Request) {
			licenciahandler.ServeStatus(w, r, db, licenciaservice.WithProveedorProvider(proveedorSvcParaLicencia))
		}).Methods(http.MethodGet)

	// ── Rutas públicas de autenticación (con rate limit) ─────────────────────
	authhandler.RegisterRoutes(router, db, jwtSecret, loginLimiter)

	// ── Subrouter protegido: JWT + control de acceso por estado ───────────────
	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(apiLimiter.Middleware())

	if skipAuth {
		// Modo desarrollo: se omite JWT y roles, se inyecta rol PROVEEDOR ficticio
		api.Use(middleware2.DevBypassAuth)
	} else {
		api.Use(middleware2.JWTAuth(jwtSecret))
		api.Use(middleware2.ControlAccesoSistema(db))
	}

	api.Handle("/health", adapt(healthHandler)).Methods("GET")
	api.Handle("/ready", adapt(readyHandler(db))).Methods("GET")

	// ── Control de acceso del sistema: solo PROVEEDOR ─────────────────────────
	proveedorRouter := api.PathPrefix("/control-acceso").Subrouter()
	if !skipAuth {
		proveedorRouter.Use(middleware2.RequireRole("PROVEEDOR"))
	}
	licenciahandler.RegisterProtectedRoutes(proveedorRouter, db, licenciaservice.WithProveedorProvider(proveedorSvcParaLicencia))

	// ── Datos maestros: ADMIN + PROVEEDOR ─────────────────────────────────────
	adminRouter := api.NewRoute().Subrouter()
	if !skipAuth {
		adminRouter.Use(middleware2.RequireRole("ADMIN", "PROVEEDOR"))
	}

	terminalhandler.RegisterRoutes(adminRouter, db)
	tipovehiculohandler.RegisterRoutes(adminRouter, db)
	empresahandler.RegisterRoutes(adminRouter, db)
	conductorhandler.RegisterRoutes(adminRouter, db)
	rutahandler.RegisterRutaRoutes(adminRouter, db)
	paradahandler.RegisterRoutes(adminRouter, db)
	tramohandler.RegisterRoutes(adminRouter, db)
	vehiculohandler.RegisterRoutes(adminRouter, db)
	asientohandler.RegisterAsientoRoutes(adminRouter, db)
	proveedorsistemahandler.RegisterRoutes(adminRouter, db)
	usuariohandler.RegisterUsuarioHandlers(adminRouter, db)

	// ── Operaciones: ADMIN + VENDEDOR + PROVEEDOR ─────────────────────────────
	operRouter := api.NewRoute().Subrouter()
	if !skipAuth {
		operRouter.Use(middleware2.RequireRole("ADMIN", "VENDEDOR", "PROVEEDOR"))
	}

	pasajerohandler.RegisterRoutes(operRouter, db)
	programacionhandler.RegisterRoutes(operRouter, db)
	pagohandler.RegisterRoutes(operRouter, db)
	encomiendahandler.RegisterRoutes(operRouter, db)
	ventahandler.RegisterRoutes(operRouter, db)
	liquidacionhandler.RegisterRoutes(operRouter, db)

	// ── OPTIONS preflight CORS ────────────────────────────────────────────────
	// NOTA: el preflight OPTIONS ya es manejado por el middleware handlers.CORS
	// (ver configs/app.go), que intercepta y responde las peticiones OPTIONS
	// ANTES de que lleguen a este router. Un handler router.Methods(OPTIONS)
	// SIN restricción de Path aquí es peligroso: en gorilla/mux, una ruta sin
	// matcher de path "matchea" implícitamente CUALQUIER URL, y al fallar solo
	// por el método, mux reporta "405 Method Not Allowed" en lugar de
	// "404 Not Found" para TODAS las rutas inexistentes del sistema (ej.
	// /api/v1/cualquier-cosa/1). Por eso se eliminó.

	return router
}

// maxLoggedBodyBytes acota cuántos bytes del body se IMPRIMEN en el log de
// peticiones, evitando líneas de log arbitrariamente grandes.
// maxBodyReadBytes acota cuántos bytes se leen en memoria del body (para
// poder restaurarlo al handler siguiente), como defensa básica ante payloads
// anormalmente grandes; 10 MiB es generoso para los JSON de esta API.
const (
	maxLoggedBodyBytes = 64 * 1024        // 64 KiB
	maxBodyReadBytes   = 10 * 1024 * 1024 // 10 MiB
)

// Middleware de logging
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := pkg.RequestIDFromContext(r.Context())
		if requestID == "" {
			requestID = "-"
		}
		logPrefix := func() string {
			return "[REQUEST_ID=" + requestID + "]"
		}

		log.Printf("%s %s %s %s", logPrefix(), r.Method, r.RequestURI, r.RemoteAddr)

		// Loguear el body solo para POST, PUT, PATCH. La lectura en memoria
		// se acota a maxBodyReadBytes (defensa ante payloads anormales) y lo
		// impreso en el log se acota aparte a maxLoggedBodyBytes.
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			limited := io.LimitReader(r.Body, maxBodyReadBytes)
			bodyBytes, err := io.ReadAll(limited)
			if err == nil && len(bodyBytes) > 0 {
				toLog := bodyBytes
				truncated := ""
				if len(toLog) > maxLoggedBodyBytes {
					toLog = toLog[:maxLoggedBodyBytes]
					truncated = " ...[truncado]"
				}
				log.Printf("%s Body: %s%s", logPrefix(), strings.ReplaceAll(string(toLog), "\n", " "), truncated)
				// Restaurar el body (hasta maxBodyReadBytes) para el siguiente handler.
				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			}
		}

		next.ServeHTTP(w, r)
		log.Printf("%s %s %s completed in %v", logPrefix(), r.Method, r.RequestURI, time.Since(start))
	})
}

func adapt(handler AppHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := pkg.RequestIDFromContext(r.Context())
		if requestID == "" {
			requestID = "-"
		}
		if err := handler(w, r); err != nil {
			appErr := pkg.AsAppError(err)
			log.Printf("[REQUEST_ID=%v] [ERROR] %s %s: %v | details: %+v", requestID, r.Method, r.RequestURI, err, appErr.Details)
			pkg.WriteError(w, r, err)
		}
	})
}

func healthHandler(w http.ResponseWriter, _ *http.Request) error {
	pkg.WriteSuccess(w, http.StatusOK, "servicio disponible", map[string]any{
		"status":  "ok",
		"service": "sistema_venta_pasajes",
		"time":    time.Now().Format(time.RFC3339),
	}, nil)
	return nil
}

func readyHandler(db *gorm.DB) AppHandler {
	return func(w http.ResponseWriter, _ *http.Request) error {
		if db == nil {
			return pkg.ServiceUnavailable("database_unavailable", "sin conexión a base de datos")
		}

		sqlDB, err := db.DB()
		if err != nil {
			return pkg.ServiceUnavailable("database_unavailable", "sin conexión a base de datos").WithCause(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		if err := sqlDB.PingContext(ctx); err != nil {
			return pkg.ServiceUnavailable("database_unavailable", "sin conexión a base de datos").WithCause(err)
		}

		pkg.WriteSuccess(w, http.StatusOK, "conexión a base de datos disponible", map[string]any{
			"status":  "ok",
			"service": "sistema_venta_pasajes",
			"time":    time.Now().Format(time.RFC3339),
		}, nil)

		return nil
	}
}
