package util

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"sistema_venta_pasajes/pkg"
)

// defaultTasaIGV es la tasa de IGV aplicada en Perú (18%). Puede sobre-
// escribirse mediante la variable de entorno VENTA_IGV_RATE (ej. "0.18"),
// evitando tener que recompilar la aplicación si cambia la tasa tributaria.
const defaultTasaIGV = 0.18

// TasaIGV retorna la tasa de IGV vigente, leyendo VENTA_IGV_RATE si está
// definida y es un valor numérico válido entre 0 y 1; en caso contrario
// retorna defaultTasaIGV.
func TasaIGV() float64 {
	raw := strings.TrimSpace(os.Getenv("VENTA_IGV_RATE"))
	if raw == "" {
		return defaultTasaIGV
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < 0 || v > 1 {
		return defaultTasaIGV
	}
	return v
}

// CalcularIGV calcula el IGV y el total a partir del subtotal, según el tipo
// de comprobante. Solo las facturas (idTipoComprobante=2) discriminan IGV;
// boletas y tickets no lo aplican (consistente con la normativa SUNAT para
// comprobantes de este sistema).
func CalcularIGV(idTipoComprobante int64, subtotal float64) (igv, total float64) {
	if idTipoComprobante == 2 {
		igv = subtotal * TasaIGV()
		return igv, subtotal + igv
	}
	return 0, subtotal
}

// ValidarCreateInput valida los campos obligatorios del input de creación.
func ValidarCreateInput(idUsuario, idTipoComprobante, idProgramacion, idPasajero, idAsiento, idTramo int64, precio float64, descuento *float64) error {
	details := map[string]string{}
	if idUsuario <= 0 {
		details["id_usuario"] = MSG_VENTA_USUARIO_REQUIRED
	}
	if idTipoComprobante <= 0 {
		details["id_tipo_comprobante"] = MSG_VENTA_COMPROBANTE_REQUIRED
	}
	if idProgramacion <= 0 {
		details["id_programacion"] = MSG_VENTA_PROGRAMACION_REQUIRED
	}
	if idPasajero <= 0 {
		details["id_pasajero"] = MSG_VENTA_PASAJERO_REQUIRED
	}
	if idAsiento <= 0 {
		details["id_asiento"] = MSG_VENTA_ASIENTO_REQUIRED
	}
	if idTramo <= 0 {
		details["id_tramo"] = MSG_VENTA_TRAMO_REQUIRED
	}
	if precio < 0 {
		details["precio"] = MSG_VENTA_PRECIO_INVALID
	}
	if descuento != nil && (*descuento < 0 || *descuento > precio) {
		details["descuento"] = MSG_VENTA_DESCUENTO_INVALID
	}
	if len(details) > 0 {
		return pkg.Validation(MSG_VENTA_VALIDATION_ERROR, details)
	}
	return nil
}

// SerieFromTipoComprobante determina la serie automáticamente según el tipo de comprobante.
// 1=BOLETA -> B001, 2=FACTURA -> F001, 3=TICKET -> T001
func SerieFromTipoComprobante(idTipo int64) (string, error) {
	switch idTipo {
	case 1:
		return "B001", nil
	case 2:
		return "F001", nil
	case 3:
		return "T001", nil
	default:
		return "", errors.New(MSG_VENTA_TIPO_COMPROBANTE_ERROR)
	}
}

// ParseDBError interpreta errores MySQL de VENTA con mensajes claros.
func ParseDBError(err error, errCode, genericMsg string) error {
	fkMessages := map[string]string{
		"FK_VENTA_PROGRAMACION":     MSG_VENTA_FK_PROGRAMACION,
		"FK_VENTA_PASAJERO":         MSG_VENTA_FK_PASAJERO,
		"FK_VENTA_ASIENTO":          MSG_VENTA_FK_ASIENTO,
		"FK_VENTA_USUARIO":          MSG_VENTA_FK_USUARIO,
		"FK_VENTA_TIPO_COMPROBANTE": MSG_VENTA_FK_COMPROBANTE,
		"FK_VENTA_TRAMO":            MSG_VENTA_FK_TRAMO,
	}
	duplicateMessages := map[string]string{
		"UQ_VENTA_PROG_ASIENTO":  MSG_VENTA_DUPLICATE_ASIENTO,
		"UQ_VENTA_PROG_PASAJERO": MSG_VENTA_DUPLICATE_PASAJERO,
	}
	return pkg.ParseDBError(err, errCode, genericMsg, fkMessages, duplicateMessages)
}
