package service

import (
	"errors"
	"fmt"
	"net/http"
	"sistema_venta_pasajes/internal/venta/domain"
	ventaInput "sistema_venta_pasajes/internal/venta/input"
	"sistema_venta_pasajes/internal/venta/repository"
	"sistema_venta_pasajes/internal/venta/util"
	"sistema_venta_pasajes/pkg"

	"gorm.io/gorm"
)

type VentaService interface {
	Create(in ventaInput.VentaCreateInput) (*ventaInput.VentaOutput, error)
	Update(id int64, in ventaInput.VentaUpdateInput) (*ventaInput.VentaOutput, error)
	Delete(id int64) error
	GetByID(id int64) (*ventaInput.VentaOutput, error)
	List(page, size int) ([]ventaInput.VentaOutput, int, error)
}

// AsientoDisponibilidad es el contrato mínimo que el módulo venta necesita
// del módulo asiento_tramo para validar y actualizar la disponibilidad de
// un asiento en un tramo. Se define aquí (en el consumidor) para desacoplar
// a venta de la implementación concreta de asiento_tramo: cualquier tipo
// que satisfaga estos 3 métodos sirve, incluido
// asiento_tramo/service.AsientoTramoService (asignación estructural de Go).
type AsientoDisponibilidad interface {
	IsAsientoDisponible(idAsiento, idTramo int64) (bool, error)
	MarkAsOccupied(idAsiento, idTramo int64, idVenta *int64) error
	MarkAsAvailable(idAsiento, idTramo int64) error
}

// AsientoDisponibilidadFactory construye una instancia de AsientoDisponibilidad
// ligada a una conexión/transacción (tx) específica. Se usa para que la
// ocupación/liberación del asiento y la escritura de la venta ocurran dentro
// de la MISMA transacción de base de datos (atomicidad).
type AsientoDisponibilidadFactory func(tx *gorm.DB) AsientoDisponibilidad

type VentaServiceImpl struct {
	db              *gorm.DB
	repo            repository.VentaRepository
	asientoTramoSvc AsientoDisponibilidad
	asientoFactory  AsientoDisponibilidadFactory
}

// NewVentaService crea el servicio de venta en modo NO transaccional
// (apto para tests unitarios con dobles de prueba). Para producción, usar
// NewVentaServiceTx para garantizar atomicidad entre venta y asiento_tramo.
func NewVentaService(repo repository.VentaRepository, asientoTramoSvc AsientoDisponibilidad) VentaService {
	return &VentaServiceImpl{repo: repo, asientoTramoSvc: asientoTramoSvc}
}

// NewVentaServiceTx crea el servicio de venta en modo transaccional: Create
// y Delete ejecutan la escritura de la venta y la ocupación/liberación del
// asiento dentro de una única transacción GORM, revirtiendo todo si
// cualquiera de los dos pasos falla (evita ventas huérfanas o doble venta
// del mismo asiento).
func NewVentaServiceTx(db *gorm.DB, repo repository.VentaRepository, asientoTramoSvc AsientoDisponibilidad, asientoFactory AsientoDisponibilidadFactory) VentaService {
	return &VentaServiceImpl{db: db, repo: repo, asientoTramoSvc: asientoTramoSvc, asientoFactory: asientoFactory}
}

const layoutDateTime = "2006-01-02 15:04:05"

func toVentaOutput(v *domain.Venta) *ventaInput.VentaOutput {
	return &ventaInput.VentaOutput{
		IDVenta:           v.IDVenta,
		IDUsuario:         v.IDUsuario,
		IDTipoComprobante: v.IDTipoComprobante,
		IDProgramacion:    v.IDProgramacion,
		IDPasajero:        v.IDPasajero,
		IDAsiento:         v.IDAsiento,
		IDTramo:           v.IDTramo,
		Precio:            v.Precio,
		Descuento:         v.Descuento,
		Serie:             v.Serie,
		Correlativo:       v.Correlativo,
		NumeroComprobante: fmt.Sprintf("%s-%06d", v.Serie, v.Correlativo),
		Nota:              v.Nota,
		Observaciones:     v.Observaciones,
		Subtotal:          v.Subtotal,
		IGV:               v.IGV,
		Total:             v.Total,
		QRCode:            v.QRCode,
		CreatedAt:         v.CreatedAt.Format(layoutDateTime),
		UpdatedAt:         v.UpdatedAt.Format(layoutDateTime),
	}
}

func (s *VentaServiceImpl) Create(in ventaInput.VentaCreateInput) (*ventaInput.VentaOutput, error) {
	pkg.TrimSpacesOnStruct(&in)

	if err := util.ValidarCreateInput(
		in.IDUsuario, in.IDTipoComprobante,
		in.IDProgramacion, in.IDPasajero, in.IDAsiento, in.IDTramo,
		in.Precio, in.Descuento,
	); err != nil {
		return nil, err
	}

	serie, err := util.SerieFromTipoComprobante(in.IDTipoComprobante)
	if err != nil {
		return nil, err
	}

	// Modo transaccional (producción): la creación de la venta y la ocupación
	// del asiento se ejecutan en la misma transacción. Si falla cualquiera de
	// las dos, GORM revierte automáticamente ambas (atomicidad real).
	if s.db != nil && s.asientoFactory != nil {
		var venta *domain.Venta
		txErr := s.db.Transaction(func(tx *gorm.DB) error {
			v, cerr := s.crearVentaYOcuparAsiento(s.repo.WithTx(tx), s.asientoFactory(tx), in, serie, false)
			if cerr != nil {
				return cerr
			}
			venta = v
			return nil
		})
		if txErr != nil {
			return nil, txErr
		}
		return toVentaOutput(venta), nil
	}

	// Modo no transaccional (tests unitarios / dobles de prueba): se mantiene
	// el rollback manual previo para no alterar el contrato de los tests.
	venta, err := s.crearVentaYOcuparAsiento(s.repo, s.asientoTramoSvc, in, serie, true)
	if err != nil {
		return nil, err
	}
	return toVentaOutput(venta), nil
}

// crearVentaYOcuparAsiento contiene la lógica de negocio compartida entre el
// modo transaccional y el no transaccional: valida disponibilidad, calcula
// montos, genera el QR, persiste la venta y ocupa el asiento.
func (s *VentaServiceImpl) crearVentaYOcuparAsiento(
	repo repository.VentaRepository,
	asientoSvc AsientoDisponibilidad,
	in ventaInput.VentaCreateInput,
	serie string,
	rollbackManual bool,
) (*domain.Venta, error) {
	disponible, err := asientoSvc.IsAsientoDisponible(in.IDAsiento, in.IDTramo)
	if err != nil {
		return nil, pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_CREATE, util.MSG_VENTA_CREATE_ERROR).WithCause(err)
	}
	if !disponible {
		return nil, pkg.BadRequest(util.ERR_CODE_DUPLICATE, util.MSG_VENTA_ASIENTO_OCUPADO)
	}

	correlativo, err := repo.NextCorrelativo(serie)
	if err != nil {
		return nil, errors.New(util.MSG_VENTA_CORRELATIVO_ERROR)
	}

	descuento := 0.0
	if in.Descuento != nil {
		descuento = *in.Descuento
	}
	subtotal := in.Precio - descuento
	igv, total := util.CalcularIGV(in.IDTipoComprobante, subtotal)

	qrData := fmt.Sprintf("VENTA|%s-%06d|PRECIO:%.2f|TOTAL:%.2f", serie, correlativo, in.Precio, total)
	qr, errQR := pkg.GenerateQRCode(qrData, 256)
	if errQR != nil {
		return nil, errors.New(util.MSG_VENTA_QR_ERROR)
	}

	venta := &domain.Venta{
		IDUsuario:         in.IDUsuario,
		IDTipoComprobante: in.IDTipoComprobante,
		IDProgramacion:    in.IDProgramacion,
		IDPasajero:        in.IDPasajero,
		IDAsiento:         in.IDAsiento,
		IDTramo:           in.IDTramo,
		Precio:            in.Precio,
		Descuento:         in.Descuento,
		Serie:             serie,
		Correlativo:       correlativo,
		Nota:              in.Nota,
		Observaciones:     in.Observaciones,
		Subtotal:          subtotal,
		IGV:               igv,
		Total:             total,
		QRCode:            qr,
	}

	if err := repo.Create(venta); err != nil {
		return nil, util.ParseDBError(err, util.ERR_CODE_CREATE, util.MSG_VENTA_CREATE_ERROR)
	}

	if err := asientoSvc.MarkAsOccupied(in.IDAsiento, in.IDTramo, &venta.IDVenta); err != nil {
		if rollbackManual {
			// Modo no transaccional: revertir manualmente la venta creada.
			_ = repo.Delete(venta.IDVenta)
		}
		// Modo transaccional: basta con retornar el error; db.Transaction
		// revierte automáticamente el INSERT de la venta.
		return nil, pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_CREATE, util.MSG_VENTA_CREATE_ERROR).WithCause(err)
	}

	return venta, nil
}

func (s *VentaServiceImpl) Update(id int64, in ventaInput.VentaUpdateInput) (*ventaInput.VentaOutput, error) {
	venta, err := s.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkg.NotFound(util.ERR_CODE_NOT_FOUND, util.MSG_VENTA_NOT_FOUND)
		}
		return nil, pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_UPDATE, util.MSG_VENTA_UPDATE_ERROR).WithCause(err)
	}
	venta.Nota = in.Nota
	venta.Observaciones = in.Observaciones
	pkg.TrimSpacesOnStruct(venta)

	if err := s.repo.Update(venta); err != nil {
		return nil, util.ParseDBError(err, util.ERR_CODE_UPDATE, util.MSG_VENTA_UPDATE_ERROR)
	}
	return toVentaOutput(venta), nil
}

func (s *VentaServiceImpl) Delete(id int64) error {
	if id <= 0 {
		return pkg.BadRequest(util.ERR_CODE_INVALID_ID, util.MSG_VENTA_NOT_FOUND)
	}

	// Modo transaccional (producción): liberar el asiento y eliminar la
	// venta en la misma transacción.
	if s.db != nil && s.asientoFactory != nil {
		return s.db.Transaction(func(tx *gorm.DB) error {
			return s.eliminarVentaYLiberarAsiento(id, s.repo.WithTx(tx), s.asientoFactory(tx))
		})
	}

	return s.eliminarVentaYLiberarAsiento(id, s.repo, s.asientoTramoSvc)
}

func (s *VentaServiceImpl) eliminarVentaYLiberarAsiento(id int64, repo repository.VentaRepository, asientoSvc AsientoDisponibilidad) error {
	venta, err := repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pkg.NotFound(util.ERR_CODE_NOT_FOUND, util.MSG_VENTA_NOT_FOUND)
		}
		return pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_DELETE, util.MSG_VENTA_DELETE_ERROR).WithCause(err)
	}

	if err := asientoSvc.MarkAsAvailable(venta.IDAsiento, venta.IDTramo); err != nil {
		return pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_DELETE, util.MSG_VENTA_DELETE_ERROR).WithCause(err)
	}

	if err := repo.Delete(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pkg.NotFound(util.ERR_CODE_NOT_FOUND, util.MSG_VENTA_NOT_FOUND)
		}
		return util.ParseDBError(err, util.ERR_CODE_DELETE, util.MSG_VENTA_DELETE_ERROR)
	}
	return nil
}

func (s *VentaServiceImpl) GetByID(id int64) (*ventaInput.VentaOutput, error) {
	if id <= 0 {
		return nil, pkg.BadRequest(util.ERR_CODE_INVALID_ID, util.MSG_VENTA_NOT_FOUND)
	}
	venta, err := s.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkg.NotFound(util.ERR_CODE_NOT_FOUND, util.MSG_VENTA_NOT_FOUND)
		}
		return nil, pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_NOT_FOUND, util.MSG_VENTA_NOT_FOUND).WithCause(err)
	}
	return toVentaOutput(venta), nil
}

func (s *VentaServiceImpl) List(page, size int) ([]ventaInput.VentaOutput, int, error) {
	offset, limit, _ := pkg.Paginate(page, size, 0)
	ventas, total, err := s.repo.List(offset, limit)
	if err != nil {
		return nil, 0, pkg.NewAppError(http.StatusInternalServerError, util.ERR_CODE_LIST, util.MSG_VENTA_LIST_ERROR).WithCause(err)
	}
	outs := make([]ventaInput.VentaOutput, 0, len(ventas))
	for _, v := range ventas {
		vCopy := v
		outs = append(outs, *toVentaOutput(&vCopy))
	}
	return outs, total, nil
}
