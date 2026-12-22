package middleware

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"sistema_venta_pasajes/pkg"
)

// maxLoggedBodyBytes limita cuántos bytes del body se vuelcan al log para
// evitar sobrecargar el logger y la memoria con payloads muy grandes.
const maxLoggedBodyBytes = 4096

// sensitiveRoutePrefixes contiene las rutas cuyo body NUNCA debe loguearse
// en texto plano porque transporta credenciales (password, tokens, etc).
var sensitiveRoutePrefixes = []string{
	"/api/v1/auth/login",
	"/api/v1/auth/register",
	"/api/v1/auth/refresh",
	"/auth/login",
	"/auth/register",
	"/auth/refresh",
}

// sensitiveFieldNames son claves JSON que se redactan si, por algún motivo,
// una ruta no identificada como sensible igualmente transporta estos campos.
var sensitiveFieldNames = []string{
	"password", "contrasena", "contraseña", "clave", "token", "secret",
}

// Logging es el middleware HTTP de registro de peticiones. Loguea método, ruta,
// IP y duración; para POST/PUT/PATCH también loguea el body, salvo en rutas
// sensibles (login/registro) o si contiene campos sensibles, en cuyo caso se
// redacta. El body se limita a maxLoggedBodyBytes para no explotar el log.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := pkg.RequestIDFromContext(r.Context())
		if requestID == "" {
			requestID = "-"
		}

		log.Printf("[REQUEST_ID=%s] %s %s %s", requestID, r.Method, r.RequestURI, r.RemoteAddr)

		if shouldLogBody(r) {
			logRequestBody(r, requestID)
		}

		next.ServeHTTP(w, r)
		log.Printf("[REQUEST_ID=%s] %s %s completed in %v", requestID, r.Method, r.RequestURI, time.Since(start))
	})
}

func shouldLogBody(r *http.Request) bool {
	return r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch
}

func logRequestBody(r *http.Request, requestID string) {
	if isSensitiveRoute(r.URL.Path) {
		log.Printf("[REQUEST_ID=%s] Body: [REDACTADO - ruta sensible]", requestID)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	// Restaurar siempre el body COMPLETO sin alterar para que el siguiente handler
	// (p. ej. json.Decode) reciba exactamente lo que el cliente envió.
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	if err != nil || len(bodyBytes) == 0 {
		return
	}

	preview := bodyBytes
	truncated := len(preview) > maxLoggedBodyBytes
	if truncated {
		preview = preview[:maxLoggedBodyBytes]
	}

	toLog := string(preview)
	if containsSensitiveField(toLog) {
		toLog = "[REDACTADO - contiene campos sensibles]"
	} else {
		toLog = strings.ReplaceAll(toLog, "\n", " ")
		if truncated {
			toLog += " ...[truncado]"
		}
	}
	log.Printf("[REQUEST_ID=%s] Body: %s", requestID, toLog)
}

func isSensitiveRoute(path string) bool {
	for _, prefix := range sensitiveRoutePrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func containsSensitiveField(body string) bool {
	lower := strings.ToLower(body)
	for _, field := range sensitiveFieldNames {
		if strings.Contains(lower, `"`+field+`"`) {
			return true
		}
	}
	return false
}


