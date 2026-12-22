package pkg

// Validatable estandariza el patrón de validación de inputs en el borde HTTP:
// cada struct de input de cada módulo implementa Validate() con sus propias
// reglas de formato/obligatoriedad, en lugar de dispersar esa lógica entre
// handlers y services con parámetros posicionales sueltos.
type Validatable interface {
	Validate() error
}

