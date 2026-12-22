package timesheet

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/avpdev/obol/internal/accruals"
	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

type WorkEntry struct {
	ID             int64   `json:"id"`
	ProfileID      int64   `json:"profile_id"`
	ProfileName    string  `json:"profile_name"`
	WorkTypeID     *int64  `json:"work_type_id,omitempty"`
	OrderID        *int64  `json:"order_id,omitempty"`
	OrderTitle     string  `json:"order_title,omitempty"`
	WorkDate       string  `json:"work_date"`
	WorkTypeName   string  `json:"work_type_name"`
	ObjectLocation string  `json:"object_location"`
	Quantity       float64 `json:"quantity"`
	Unit           string  `json:"unit"`
	UnitPrice      float64 `json:"unit_price"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	Total          float64 `json:"total"`
	TotalCents     int64   `json:"total_cents"`
	Currency       string  `json:"currency"`
	Comment        string  `json:"comment"`
	IsPaid         bool    `json:"is_paid"`
	PaidAt         *string `json:"paid_at,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type WorkTypeSummary struct {
	WorkTypeName  string  `json:"work_type_name"`
	Unit          string  `json:"unit"`
	EntriesCount  int     `json:"entries_count"`
	TotalQuantity float64 `json:"total_quantity"`
	Total         float64 `json:"total"`
	TotalCents    int64   `json:"total_cents"`
}

type HistoryResponse struct {
	Entries       []WorkEntry       `json:"entries"`
	TotalEntries  int               `json:"total_entries"`
	TotalQuantity float64           `json:"total_quantity"`
	TotalAmount   float64           `json:"total_amount"`
	TotalCents    int64             `json:"total_cents"`
	ByWorkType    []WorkTypeSummary `json:"by_work_type"`
}

type ListFilter struct {
	Month        string // YYYY-MM
	Date         string // YYYY-MM-DD (takes precedence over Month if set)
	ProfileID    *int64
	WorkTypeID   *int64
	OrderID      *int64
	UnlinkedOnly bool
}

type CreateInput struct {
	ProfileID      int64    `json:"profile_id"`
	WorkTypeID     int64    `json:"work_type_id"`
	CustomName     string   `json:"custom_name,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	UnitPrice      *float64 `json:"unit_price,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	SaveToCatalog  bool     `json:"save_to_catalog,omitempty"`
	OrderID        *int64   `json:"order_id,omitempty"`
	WorkDate       string   `json:"work_date"`
	ObjectLocation string   `json:"object_location"`
	Quantity       float64  `json:"quantity"`
	Comment        string   `json:"comment"`
}

type UpdateInput struct {
	WorkTypeID     *int64   `json:"work_type_id,omitempty"`
	OrderID        *int64   `json:"order_id,omitempty"`
	ClearOrder     bool     `json:"clear_order,omitempty"`
	WorkDate       *string  `json:"work_date,omitempty"`
	ObjectLocation *string  `json:"object_location,omitempty"`
	Quantity       *float64 `json:"quantity,omitempty"`
	Comment        *string  `json:"comment,omitempty"`
}

type Service struct {
	db       *sql.DB
	profiles *profiles.Service
	accruals *accruals.Service
}

func NewService(db *sql.DB, profilesSvc *profiles.Service, accrualsSvc *accruals.Service) *Service {
	return &Service{db: db, profiles: profilesSvc, accruals: accrualsSvc}
}

func (s *Service) List(ctx context.Context, userID int64, filter ListFilter) (*HistoryResponse, error) {
	if filter.ProfileID != nil && *filter.ProfileID > 0 {
		if err := s.profiles.VerifyOwnership(ctx, userID, *filter.ProfileID); err != nil {
			return nil, err
		}
	}

	var where []string
	var args []any
	where = append(where, "wp.user_id = ?")
	args = append(args, userID)

	if strings.TrimSpace(filter.Date) != "" {
		d, err := model.ValidateDate(filter.Date)
		if err != nil {
			return nil, err
		}
		where = append(where, "we.work_date = ?")
		args = append(args, d)
	} else if strings.TrimSpace(filter.Month) != "" {
		startDate, endDate, _, err := model.MonthBounds(filter.Month)
		if err != nil {
			return nil, err
		}
		where = append(where, "we.work_date >= ? AND we.work_date <= ?")
		args = append(args, startDate, endDate)
	}

	if filter.ProfileID != nil && *filter.ProfileID > 0 {
		where = append(where, "we.profile_id = ?")
		args = append(args, *filter.ProfileID)
	}
	if filter.WorkTypeID != nil && *filter.WorkTypeID > 0 {
		where = append(where, "we.work_type_id = ?")
		args = append(args, *filter.WorkTypeID)
	}
	if filter.UnlinkedOnly {
		where = append(where, "we.order_id IS NULL")
	} else if filter.OrderID != nil && *filter.OrderID > 0 {
		where = append(where, "we.order_id = ?")
		args = append(args, *filter.OrderID)
	}

	query := fmt.Sprintf(`
		SELECT we.id, we.profile_id, wp.name, we.work_type_id, we.order_id, COALESCE(o.title, ''),
		       we.work_date, we.work_type_name, we.object_location, we.quantity, we.unit,
		       we.unit_price_cents, we.total_cents,
		       CASE WHEN we.currency <> '' THEN we.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       we.comment, we.is_paid, we.paid_at,
		       we.created_at, we.updated_at
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN orders o ON o.id = we.order_id
		WHERE %s
		ORDER BY we.work_date DESC, we.id DESC
	`, strings.Join(where, " AND "))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list work entries: %w", err)
	}
	defer rows.Close()

	resp := &HistoryResponse{
		Entries:    []WorkEntry{},
		ByWorkType: []WorkTypeSummary{},
	}
	type aggKey struct {
		name string
		unit string
	}
	aggMap := map[aggKey]*WorkTypeSummary{}
	var aggOrder []aggKey

	for rows.Next() {
		e, err := scanWorkEntry(rows)
		if err != nil {
			return nil, err
		}
		resp.Entries = append(resp.Entries, e)
		resp.TotalEntries++
		resp.TotalQuantity += e.Quantity
		resp.TotalCents += e.TotalCents

		k := aggKey{name: e.WorkTypeName, unit: e.Unit}
		item, ok := aggMap[k]
		if !ok {
			item = &WorkTypeSummary{WorkTypeName: e.WorkTypeName, Unit: e.Unit}
			aggMap[k] = item
			aggOrder = append(aggOrder, k)
		}
		item.EntriesCount++
		item.TotalQuantity += e.Quantity
		item.TotalCents += e.TotalCents
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate work entries: %w", err)
	}

	resp.TotalAmount = model.CentsToFloat(resp.TotalCents)
	for _, k := range aggOrder {
		item := aggMap[k]
		item.Total = model.CentsToFloat(item.TotalCents)
		resp.ByWorkType = append(resp.ByWorkType, *item)
	}

	return resp, nil
}

func (s *Service) Get(ctx context.Context, userID, entryID int64) (*WorkEntry, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT we.id, we.profile_id, wp.name, we.work_type_id, we.order_id, COALESCE(o.title, ''),
		       we.work_date, we.work_type_name, we.object_location, we.quantity, we.unit,
		       we.unit_price_cents, we.total_cents,
		       CASE WHEN we.currency <> '' THEN we.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       we.comment, we.is_paid, we.paid_at,
		       we.created_at, we.updated_at
		FROM work_entries we
		JOIN work_profiles wp ON wp.id = we.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN orders o ON o.id = we.order_id
		WHERE we.id = ? AND wp.user_id = ?
	`, entryID, userID)

	e, err := scanWorkEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get work entry: %w", err)
	}
	return &e, nil
}

func (s *Service) Create(ctx context.Context, userID int64, input CreateInput) (*WorkEntry, error) {
	if input.ProfileID <= 0 {
		return nil, model.NewValidationError("выберите рабочий профиль")
	}
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}
	if input.Quantity <= 0 {
		return nil, model.NewValidationError("количество должно быть больше нуля")
	}
	workDate, err := model.ValidateDate(input.WorkDate)
	if err != nil {
		return nil, err
	}
	if s.accruals != nil {
		if err := s.accruals.EnsureMonthOpen(ctx, userID, input.ProfileID, workDate[:7]); err != nil {
			return nil, err
		}
	}

	var wtID sql.NullInt64
	var wtName, wtUnit string
	var wtPriceCents int64

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create work entry tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var entryCur string
	if input.WorkTypeID > 0 {
		// Lookup active work_type strictly inside the target profile.
		var wtActive int
		err = tx.QueryRowContext(ctx, `
			SELECT name, unit, unit_price_cents, currency, is_active
			FROM work_types
			WHERE id = ? AND profile_id = ?
		`, input.WorkTypeID, input.ProfileID).Scan(&wtName, &wtUnit, &wtPriceCents, &entryCur, &wtActive)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.NewValidationError("вид работы не найден в выбранном профиле")
		}
		if err != nil {
			return nil, fmt.Errorf("lookup work type: %w", err)
		}
		if wtActive == 0 {
			return nil, model.NewValidationError("неактивный вид работы нельзя выбрать для новой записи")
		}
		wtID = sql.NullInt64{Int64: input.WorkTypeID, Valid: true}
	} else {
		wtName = strings.TrimSpace(input.CustomName)
		if wtName == "" {
			return nil, model.NewValidationError("укажите название выполненной работы или выберите позицию из справочника")
		}
		wtUnit = strings.TrimSpace(input.Unit)
		if wtUnit == "" {
			wtUnit = "шт"
		}
		if input.UnitPrice == nil || *input.UnitPrice < 0 {
			return nil, model.NewValidationError("укажите корректную стоимость единицы (>= 0)")
		}
		wtPriceCents = model.RoundCents(*input.UnitPrice)

		if input.SaveToCatalog {
			saveCur := strings.ToUpper(strings.TrimSpace(input.Currency))
			resWT, err := tx.ExecContext(ctx, `
				INSERT INTO work_types (profile_id, name, unit, unit_price_cents, currency, description, is_active)
				VALUES (?, ?, ?, ?, ?, '', 1)
			`, input.ProfileID, wtName, wtUnit, wtPriceCents, saveCur)
			if err != nil {
				return nil, fmt.Errorf("save custom work to catalog: %w", err)
			}
			newWTID, err := resWT.LastInsertId()
			if err == nil && newWTID > 0 {
				wtID = sql.NullInt64{Int64: newWTID, Valid: true}
			}
		}
	}

	var orderID sql.NullInt64
	if input.OrderID != nil && *input.OrderID > 0 {
		var orderCur string
		err := tx.QueryRowContext(ctx, `SELECT currency FROM orders WHERE id = ? AND profile_id = ?`, *input.OrderID, input.ProfileID).Scan(&orderCur)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.NewValidationError("заказ не найден в выбранном профиле")
		}
		if err != nil {
			return nil, fmt.Errorf("verify order profile: %w", err)
		}
		orderID = sql.NullInt64{Int64: *input.OrderID, Valid: true}
		if entryCur == "" && orderCur != "" {
			entryCur = orderCur
		}
	}
	if c := strings.ToUpper(strings.TrimSpace(input.Currency)); c != "" {
		entryCur = c
	}

	totalCents := model.CalcWorkTotalCents(input.Quantity, wtPriceCents)

	res, err := tx.ExecContext(ctx, `
		INSERT INTO work_entries (profile_id, work_type_id, order_id, work_date, work_type_name, object_location, quantity, unit, unit_price_cents, total_cents, currency, comment)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, input.ProfileID, wtID, orderID, workDate, wtName, strings.TrimSpace(input.ObjectLocation), input.Quantity, wtUnit, wtPriceCents, totalCents, entryCur, strings.TrimSpace(input.Comment))
	if err != nil {
		return nil, fmt.Errorf("insert work entry: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("work entry last insert id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit work entry: %w", err)
	}
	return s.Get(ctx, userID, id)
}

func (s *Service) Update(ctx context.Context, userID, entryID int64, input UpdateInput) (*WorkEntry, error) {
	existing, err := s.Get(ctx, userID, entryID)
	if err != nil {
		return nil, err
	}
	if s.accruals != nil {
		if err := s.accruals.EnsureMonthOpen(ctx, userID, existing.ProfileID, existing.WorkDate[:7]); err != nil {
			return nil, err
		}
	}

	workDate := existing.WorkDate
	if input.WorkDate != nil {
		d, err := model.ValidateDate(*input.WorkDate)
		if err != nil {
			return nil, err
		}
		workDate = d
		if s.accruals != nil && workDate[:7] != existing.WorkDate[:7] {
			if err := s.accruals.EnsureMonthOpen(ctx, userID, existing.ProfileID, workDate[:7]); err != nil {
				return nil, err
			}
		}
	}

	quantity := existing.Quantity
	if input.Quantity != nil {
		if *input.Quantity <= 0 {
			return nil, model.NewValidationError("количество должно быть больше нуля")
		}
		quantity = *input.Quantity
	}

	objectLocation := existing.ObjectLocation
	if input.ObjectLocation != nil {
		objectLocation = strings.TrimSpace(*input.ObjectLocation)
	}
	comment := existing.Comment
	if input.Comment != nil {
		comment = strings.TrimSpace(*input.Comment)
	}

	var orderID sql.NullInt64
	if existing.OrderID != nil {
		orderID = sql.NullInt64{Int64: *existing.OrderID, Valid: true}
	}
	if input.ClearOrder {
		orderID = sql.NullInt64{}
	} else if input.OrderID != nil {
		if *input.OrderID <= 0 {
			orderID = sql.NullInt64{}
		} else {
			var exists int
			err := s.db.QueryRowContext(ctx, `SELECT 1 FROM orders WHERE id = ? AND profile_id = ?`, *input.OrderID, existing.ProfileID).Scan(&exists)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, model.NewValidationError("заказ не найден в выбранном профиле")
			}
			if err != nil {
				return nil, fmt.Errorf("verify order profile: %w", err)
			}
			orderID = sql.NullInt64{Int64: *input.OrderID, Valid: true}
		}
	}

	var wtID sql.NullInt64
	if existing.WorkTypeID != nil {
		wtID = sql.NullInt64{Int64: *existing.WorkTypeID, Valid: true}
	}
	wtName := existing.WorkTypeName
	wtUnit := existing.Unit
	wtPriceCents := existing.UnitPriceCents
	wtCurrency := existing.Currency

	if input.WorkTypeID != nil && (existing.WorkTypeID == nil || *input.WorkTypeID != *existing.WorkTypeID) {
		var wtActive int
		err := s.db.QueryRowContext(ctx, `
			SELECT name, unit, unit_price_cents, currency, is_active
			FROM work_types
			WHERE id = ? AND profile_id = ?
		`, *input.WorkTypeID, existing.ProfileID).Scan(&wtName, &wtUnit, &wtPriceCents, &wtCurrency, &wtActive)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.NewValidationError("вид работы не найден в выбранном профиле")
		}
		if err != nil {
			return nil, fmt.Errorf("lookup new work type: %w", err)
		}
		if wtActive == 0 {
			return nil, model.NewValidationError("неактивный вид работы нельзя выбрать")
		}
		wtID = sql.NullInt64{Int64: *input.WorkTypeID, Valid: true}
	}

	totalCents := model.CalcWorkTotalCents(quantity, wtPriceCents)

	if _, err := s.db.ExecContext(ctx, `
		UPDATE work_entries
		SET work_type_id = ?, order_id = ?, work_date = ?, work_type_name = ?, object_location = ?,
		    quantity = ?, unit = ?, unit_price_cents = ?, total_cents = ?, currency = ?, comment = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, wtID, orderID, workDate, wtName, objectLocation, quantity, wtUnit, wtPriceCents, totalCents, wtCurrency, comment, entryID); err != nil {
		return nil, fmt.Errorf("update work entry: %w", err)
	}

	return s.Get(ctx, userID, entryID)
}

func (s *Service) SetPaid(ctx context.Context, userID, entryID int64, paid bool) (*WorkEntry, error) {
	existing, err := s.Get(ctx, userID, entryID)
	if err != nil {
		return nil, err
	}
	if s.accruals != nil {
		if err := s.accruals.EnsureMonthOpen(ctx, userID, existing.ProfileID, existing.WorkDate[:7]); err != nil {
			return nil, err
		}
	}
	if paid {
		_, err := s.db.ExecContext(ctx, `
			UPDATE work_entries
			SET is_paid = 1, paid_at = COALESCE(paid_at, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, entryID)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.db.ExecContext(ctx, `
			UPDATE work_entries
			SET is_paid = 0, paid_at = NULL, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, entryID)
		if err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, userID, entryID)
}

func (s *Service) Delete(ctx context.Context, userID, entryID int64) error {
	existing, err := s.Get(ctx, userID, entryID)
	if err != nil {
		return err
	}
	if s.accruals != nil {
		if err := s.accruals.EnsureMonthOpen(ctx, userID, existing.ProfileID, existing.WorkDate[:7]); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM work_entries WHERE id = ?`, entryID); err != nil {
		return fmt.Errorf("delete work entry: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanWorkEntry(r rowScanner) (WorkEntry, error) {
	var e WorkEntry
	var wtID, orderID sql.NullInt64
	var paidInt int
	var paidAt sql.NullString
	if err := r.Scan(
		&e.ID, &e.ProfileID, &e.ProfileName, &wtID, &orderID, &e.OrderTitle,
		&e.WorkDate, &e.WorkTypeName, &e.ObjectLocation, &e.Quantity, &e.Unit,
		&e.UnitPriceCents, &e.TotalCents, &e.Currency, &e.Comment, &paidInt, &paidAt, &e.CreatedAt, &e.UpdatedAt,
	); err != nil {
		return WorkEntry{}, err
	}
	if wtID.Valid {
		e.WorkTypeID = &wtID.Int64
	}
	if orderID.Valid {
		e.OrderID = &orderID.Int64
	}
	e.IsPaid = paidInt != 0
	if paidAt.Valid && paidAt.String != "" {
		e.PaidAt = &paidAt.String
	}
	e.UnitPrice = model.CentsToFloat(e.UnitPriceCents)
	e.Total = model.CentsToFloat(e.TotalCents)
	return e, nil
}
