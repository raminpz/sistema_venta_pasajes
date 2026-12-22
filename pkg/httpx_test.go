package pkg

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
)

func TestParseInt64Param_OK(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x/42", nil)
	r = mux.SetURLVars(r, map[string]string{"id": "42"})
	v, err := ParseInt64Param(r, "id")
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if v != 42 {
		t.Errorf("esperado 42, obtenido %d", v)
	}
}

func TestParseInt64Param_Invalido(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x/abc", nil)
	r = mux.SetURLVars(r, map[string]string{"id": "abc"})
	_, err := ParseInt64Param(r, "id")
	if err == nil {
		t.Fatal("se esperaba error por id no numérico")
	}
	appErr := AsAppError(err)
	if appErr.Status != http.StatusBadRequest {
		t.Errorf("esperado 400, obtenido %d", appErr.Status)
	}
}

func TestParseIntParam_OK(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x/7", nil)
	r = mux.SetURLVars(r, map[string]string{"id_vehiculo": "7"})
	v, err := ParseIntParam(r, "id_vehiculo")
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if v != 7 {
		t.Errorf("esperado 7, obtenido %d", v)
	}
}

type decodeTestPayload struct {
	Nombre string `json:"nombre"`
	Edad   int    `json:"edad"`
}

func TestDecodeJSON_OK(t *testing.T) {
	body := bytes.NewBufferString(`{"nombre":"Juan","edad":30}`)
	r := httptest.NewRequest(http.MethodPost, "/x", body)
	v, err := DecodeJSON[decodeTestPayload](r)
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if v.Nombre != "Juan" || v.Edad != 30 {
		t.Errorf("payload decodificado incorrecto: %+v", v)
	}
}

func TestDecodeJSON_JSONInvalido(t *testing.T) {
	body := bytes.NewBufferString(`{"nombre":`)
	r := httptest.NewRequest(http.MethodPost, "/x", body)
	_, err := DecodeJSON[decodeTestPayload](r)
	if err == nil {
		t.Fatal("se esperaba error por JSON inválido")
	}
}

func TestDecodeJSON_BodyVacio(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/x", bytes.NewBufferString(""))
	_, err := DecodeJSON[decodeTestPayload](r)
	if err == nil {
		t.Fatal("se esperaba error por body vacío")
	}
}

