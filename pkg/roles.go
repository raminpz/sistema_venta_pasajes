package pkg

// Rol representa los roles de usuario soportados por el sistema.
// Usar este tipo evita strings "mágicos" sueltos en el código de rutas/middlewares,
// donde un simple typo rompería silenciosamente el control de acceso.
type Rol string

const (
	RolAdmin     Rol = "ADMIN"
	RolVendedor  Rol = "VENDEDOR"
	RolProveedor Rol = "PROVEEDOR"
)

// String implementa Stringer para permitir pasar Rol donde se espera string.
func (r Rol) String() string {
	return string(r)
}

// RolesToStrings convierte una lista de Rol a []string, útil para interoperar
// con firmas de funciones existentes como RequireRole(roles ...string).
func RolesToStrings(roles ...Rol) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = string(r)
	}
	return out
}

