package pkg

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

// ParseInt64Param extrae y convierte un parámetro de ruta (mux.Vars) a int64.
// Retorna un *AppError BadRequest listo para responder si el valor es inválido.
func ParseInt64Param(r *http.Request, key string) (int64, error) {
	raw := mux.Vars(r)[key]
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, BadRequest("invalid_id", "identificador inválido: "+key)
	}
	return id, nil
}

// ParseIntParam extrae y convierte un parámetro de ruta (mux.Vars) a int.
func ParseIntParam(r *http.Request, key string) (int, error) {
	raw := mux.Vars(r)[key]
	id, err := strconv.Atoi(raw)
	if err != nil {
		return 0, BadRequest("invalid_id", "identificador inválido: "+key)
	}
	return id, nil
}

// DecodeJSON decodifica el body JSON de la petición en un valor de tipo T.
// Envuelve los errores de decodificación en un *AppError BadRequest uniforme
// para todos los handlers, evitando repetir el mismo boilerplate en cada módulo.
func DecodeJSON[T any](r *http.Request) (T, error) {
	var v T
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return v, BadRequest("invalid_json", "el cuerpo JSON es inválido o está vacío").WithCause(err)
	}
	return v, nil
}

