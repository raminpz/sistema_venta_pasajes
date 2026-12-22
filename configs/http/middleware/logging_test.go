package middleware_test

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sistema_venta_pasajes/configs/http/middleware"
	"sistema_venta_pasajes/pkg"
)

// captureLog redirige temporalmente la salida de log.Default() a un buffer
// y devuelve una función para restaurarla junto con el contenido capturado.
func captureLog() (*bytes.Buffer, func()) {
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	return &buf, func() { log.SetOutput(orig) }
}

func echoBodyHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func TestLogging_RutaSensible_NoExponeBody(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	body := `{"email":"user@test.com","password":"superSecreto123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req = req.WithContext(pkg.WithRequestID(req.Context(), "rid-1"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if strings.Contains(buf.String(), "superSecreto123") {
		t.Error("el password no debe aparecer en el log de una ruta sensible")
	}
	if !strings.Contains(buf.String(), "REDACTADO") {
		t.Error("se esperaba la marca [REDACTADO] en el log")
	}
	// El handler debe seguir recibiendo el body completo
	if w.Body.String() != body {
		t.Error("el body debe preservarse intacto para el siguiente handler")
	}
}

func TestLogging_CampoSensibleEnRutaNoListada_SeRedacta(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	body := `{"nombre":"Juan","password":"otroSecreto"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/usuario", strings.NewReader(body))
	req = req.WithContext(pkg.WithRequestID(req.Context(), "rid-2"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if strings.Contains(buf.String(), "otroSecreto") {
		t.Error("el password no debe aparecer en el log aunque la ruta no esté en la lista fija")
	}
	if w.Body.String() != body {
		t.Error("el body debe preservarse intacto para el siguiente handler")
	}
}

func TestLogging_RutaNormal_LogueaBodyCompleto(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	body := `{"nombre":"Juan","edad":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pasajero", strings.NewReader(body))
	req = req.WithContext(pkg.WithRequestID(req.Context(), "rid-3"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if !strings.Contains(buf.String(), `"nombre":"Juan"`) {
		t.Error("el body de rutas no sensibles debe loguearse")
	}
	if w.Body.String() != body {
		t.Error("el body debe preservarse intacto para el siguiente handler")
	}
}

func TestLogging_BodyMuyGrande_SeTrunca(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	bigValue := strings.Repeat("A", 5000)
	body := `{"campo":"` + bigValue + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pasajero", strings.NewReader(body))
	req = req.WithContext(pkg.WithRequestID(req.Context(), "rid-4"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if !strings.Contains(buf.String(), "truncado") {
		t.Error("se esperaba la marca de truncado en el log para bodies grandes")
	}
	// El handler destino debe seguir recibiendo el body ORIGINAL completo, sin truncar.
	if w.Body.String() != body {
		t.Error("el body entregado al siguiente handler no debe truncarse, solo el log")
	}
}

func TestLogging_GET_NoLogueaBody(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/pasajero", nil)
	req = req.WithContext(pkg.WithRequestID(req.Context(), "rid-5"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if strings.Contains(buf.String(), "Body:") {
		t.Error("GET no debe loguear body")
	}
}

func TestLogging_IncluyeRequestIDCorrecto(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req = req.WithContext(pkg.WithRequestID(req.Context(), "abc-123"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if !strings.Contains(buf.String(), "REQUEST_ID=abc-123") {
		t.Error("el log debe incluir el request_id propagado por el contexto")
	}
}

func TestLogging_SinRequestIDEnContexto_UsaGuion(t *testing.T) {
	buf, restore := captureLog()
	defer restore()

	handler := middleware.Logging(http.HandlerFunc(echoBodyHandler))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if !strings.Contains(buf.String(), "REQUEST_ID=-") {
		t.Error("sin request_id en contexto debe loguearse '-'")
	}
}

