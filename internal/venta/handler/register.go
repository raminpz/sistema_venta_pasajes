package handler

import (
	asientoTramoRepository "sistema_venta_pasajes/internal/asiento_tramo/repository"
	asientoTramoService "sistema_venta_pasajes/internal/asiento_tramo/service"
	"sistema_venta_pasajes/internal/venta/repository"
	"sistema_venta_pasajes/internal/venta/service"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

// RegisterRoutes registra las rutas RESTful de venta en el router principal.
// Usa NewVentaServiceTx para que la creación/eliminación de una venta y la
// ocupación/liberación del asiento asociado se ejecuten de forma atómica
// dentro de una única transacción de base de datos.
func RegisterRoutes(r *mux.Router, db *gorm.DB) {
	repo := repository.NewVentaRepository(db)

	atRepo := asientoTramoRepository.NewAsientoTramoRepository(db)
	atSvc := asientoTramoService.NewAsientoTramoService(atRepo)

	asientoFactory := func(tx *gorm.DB) service.AsientoDisponibilidad {
		return atSvc.WithTx(tx)
	}

	svc := service.NewVentaServiceTx(db, repo, atSvc, asientoFactory)
	h := NewVentaHandler(svc)
	r.HandleFunc("/venta", h.Create).Methods("POST")
	r.HandleFunc("/venta", h.List).Methods("GET")
	r.HandleFunc("/ventas", h.List).Methods("GET")
	r.HandleFunc("/venta/{id}", h.GetByID).Methods("GET")
	r.HandleFunc("/venta/{id}", h.Update).Methods("PUT")
	r.HandleFunc("/venta/{id}", h.Delete).Methods("DELETE")
}
