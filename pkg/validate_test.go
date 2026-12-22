package pkg

import "testing"

func TestValidatePhone(t *testing.T) {
	casos := map[string]bool{
		"987654321": true,
		"12345678":  false, // 8 dígitos
		"abcdefghi": false,
		"9876543210": false, // 10 dígitos
	}
	for input, esperado := range casos {
		if got := ValidatePhone(input); got != esperado {
			t.Errorf("ValidatePhone(%q)=%v, esperado %v", input, got, esperado)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	casos := map[string]bool{
		"user@example.com":     true,
		"user.name@sub.co":     true,
		"invalido":             false,
		"@sinusuario.com":      false,
		"user@sindominio":      false,
	}
	for input, esperado := range casos {
		if got := ValidateEmail(input); got != esperado {
			t.Errorf("ValidateEmail(%q)=%v, esperado %v", input, got, esperado)
		}
	}
}

func TestValidateDate(t *testing.T) {
	if !ValidateDate("2026-01-15") {
		t.Error("fecha válida rechazada")
	}
	if ValidateDate("15-01-2026") {
		t.Error("formato inválido aceptado")
	}
	if ValidateDate("") {
		t.Error("cadena vacía no debe ser válida")
	}
}

func TestValidateRUC(t *testing.T) {
	if !ValidateRUC("20123456789") {
		t.Error("RUC válido de 11 dígitos rechazado")
	}
	if ValidateRUC("123") {
		t.Error("RUC con menos dígitos no debe ser válido")
	}
}

