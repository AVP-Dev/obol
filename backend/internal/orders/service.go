package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

const (
	StatusNew        = "new"
	StatusInProgress = "in_progress"
	StatusPending    = "pending"
	StatusCompleted  = "completed"
	StatusCancelled  = "cancelled"
)

func IsValidStatus(status string) bool {
	switch status {
	case StatusNew, StatusInProgress, StatusPending, StatusCompleted, StatusCancelled:
		return true
	default:
		return false
	}
}

type Client struct {
	ID          int64  `json:"id"`
	ProfileID   int64  `json:"profile_id"`
	Name        string `json:"name"`
	ContactInfo string `json:"contact_info"`
	Notes       string `json:"notes"`
	CreatedAt   string `json:"created_at"`
}

type StatusHistoryItem struct {
	ID         int64  `json:"id"`
	OrderID    int64  `json:"order_id"`
	FromStatus string `json:"from_status"`
	ToStatus   string `json:"to_status"`
	Comment    string `json:"comment"`
	ChangedAt  string `json:"changed_at"`
}

type Order struct {
	ID                   int64             `json:"id"`
	ProfileID            int64             `json:"profile_id"`
	ProfileName          string            `json:"profile_name"`
	ClientID             *int64            `json:"client_id,omitempty"`
	Title                string            `json:"title"`
	ClientName           string            `json:"client_name"`
	ContactInfo          string            `json:"contact_info"`
	Description          string            `json:"description"`
	Deadline             *string           `json:"deadline,omitempty"`
	Price                *float64          `json:"price,omitempty"`
	PriceCents           *int64            `json:"price_cents,omitempty"`
	Currency             string            `json:"currency"`
	Status               string            `json:"status"`
	IsOverdue            bool              `json:"is_overdue"`
	Comments             string            `json:"comments"`
	CustomFields         map[string]string `json:"custom_fields"`
	WorkEntriesCount     int               `json:"work_entries_count"`
	WorkEntriesTotal     float64           `json:"work_entries_total"`
	WorkEntriesTotalCent int64             `json:"work_entries_total_cents"`
	IsPaid               bool              `json:"is_paid"`
	PaidAt               *string           `json:"paid_at,omitempty"`
	CreatedAt            string            `json:"created_at"`
	UpdatedAt            string            `json:"updated_at"`
	ClosedAt             *string           `json:"closed_at,omitempty"`
}

type OrderDetail struct {
	Order   Order               `json:"order"`
	History []StatusHistoryItem `json:"history"`
}

type ListFilter struct {
	ProfileID   *int64
	Status      string
	ClientName  string
	Search      string
	OverdueOnly bool
	SortBy      string // deadline | newest | entries_total
}

type CreateInput struct {
	ProfileID    int64             `json:"profile_id"`
	Title        string            `json:"title"`
	ClientName   string            `json:"client_name"`
	ContactInfo  string            `json:"contact_info"`
	Description  string            `json:"description"`
	Deadline     *string           `json:"deadline,omitempty"`
	Price        *float64          `json:"price,omitempty"`
	Currency     string            `json:"currency,omitempty"`
	Status       string            `json:"status"`
	Comments     string            `json:"comments"`
	CustomFields map[string]string `json:"custom_fields,omitempty"`
}

type UpdateInput struct {
	Title        *string           `json:"title,omitempty"`
	ClientName   *string           `json:"client_name,omitempty"`
	ContactInfo  *string           `json:"contact_info,omitempty"`
	Description  *string           `json:"description,omitempty"`
	Deadline     *string           `json:"deadline,omitempty"`
	ClearDeadln  bool              `json:"clear_deadline,omitempty"`
	Price        *float64          `json:"price,omitempty"`
	ClearPrice   bool              `json:"clear_price,omitempty"`
	Currency     *string           `json:"currency,omitempty"`
	Status       *string           `json:"status,omitempty"`
	Comments     *string           `json:"comments,omitempty"`
	CustomFields map[string]string `json:"custom_fields,omitempty"`
	StatusNote   string            `json:"status_note,omitempty"`
}

type Service struct {
	db       *sql.DB
	profiles *profiles.Service
}

func NewService(db *sql.DB, profilesSvc *profiles.Service) *Service {
	return &Service{db: db, profiles: profilesSvc}
}

func (s *Service) List(ctx context.Context, userID int64, filter ListFilter) ([]Order, error) {
	if filter.ProfileID != nil && *filter.ProfileID > 0 {
		if err := s.profiles.VerifyOwnership(ctx, userID, *filter.ProfileID); err != nil {
			return nil, err
		}
	}

	var where []string
	var args []any
	where = append(where, "wp.user_id = ?")
	args = append(args, userID)

	if filter.ProfileID != nil && *filter.ProfileID > 0 {
		where = append(where, "o.profile_id = ?")
		args = append(args, *filter.ProfileID)
	}
	if filter.Status != "" && filter.Status != "all" {
		if !IsValidStatus(filter.Status) {
			return nil, model.NewValidationError("недопустимый статус заказа")
		}
		where = append(where, "o.status = ?")
		args = append(args, filter.Status)
	}
	if c := strings.TrimSpace(filter.ClientName); c != "" && c != "all" {
		where = append(where, "o.client_name = ?")
		args = append(args, c)
	}
	searchLower := strings.ToLower(strings.TrimSpace(filter.Search))
	today := time.Now().Format("2006-01-02")
	if filter.OverdueOnly {
		where = append(where, "o.deadline IS NOT NULL AND o.deadline != '' AND o.deadline < ? AND o.status IN ('new','in_progress','pending')")
		args = append(args, today)
	}

	orderClause := `
		CASE WHEN o.status IN ('completed','cancelled') THEN 1 ELSE 0 END ASC,
		CASE WHEN o.deadline IS NULL OR o.deadline = '' THEN 1 ELSE 0 END ASC,
		o.deadline ASC,
		o.id DESC
	`
	switch filter.SortBy {
	case "newest":
		orderClause = `o.id DESC`
	case "entries_total":
		orderClause = `COALESCE(we_agg.tot, 0) DESC, o.id DESC`
	}

	query := fmt.Sprintf(`
		SELECT o.id, o.profile_id, wp.name, o.client_id, o.title, o.client_name, o.contact_info,
		       o.description, o.deadline, o.price_cents,
		       CASE WHEN o.currency <> '' THEN o.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       o.status, o.comments, o.custom_fields_json,
		       o.is_paid, o.paid_at, o.created_at, o.updated_at, o.closed_at,
		       COALESCE(we_agg.cnt, 0), COALESCE(we_agg.tot, 0)
		FROM orders o
		JOIN work_profiles wp ON wp.id = o.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		LEFT JOIN (
			SELECT order_id, COUNT(1) AS cnt, COALESCE(SUM(total_cents), 0) AS tot
			FROM work_entries
			WHERE order_id IS NOT NULL
			GROUP BY order_id
		) we_agg ON we_agg.order_id = o.id
		WHERE %s
		ORDER BY %s
	`, strings.Join(where, " AND "), orderClause)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	result := []Order{}
	for rows.Next() {
		ord, err := scanOrder(rows, today)
		if err != nil {
			return nil, err
		}
		if searchLower != "" {
			if !strings.Contains(strings.ToLower(ord.Title), searchLower) &&
				!strings.Contains(strings.ToLower(ord.ClientName), searchLower) &&
				!strings.Contains(strings.ToLower(ord.Description), searchLower) {
				continue
			}
		}
		result = append(result, ord)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	return result, nil
}

func (s *Service) GetDetail(ctx context.Context, userID, orderID int64) (*OrderDetail, error) {
	today := time.Now().Format("2006-01-02")
	row := s.db.QueryRowContext(ctx, `
		SELECT o.id, o.profile_id, wp.name, o.client_id, o.title, o.client_name, o.contact_info,
		       o.description, o.deadline, o.price_cents,
		       CASE WHEN o.currency <> '' THEN o.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       o.status, o.comments, o.custom_fields_json,
		       o.is_paid, o.paid_at, o.created_at, o.updated_at, o.closed_at,
		       COALESCE((SELECT COUNT(1) FROM work_entries we WHERE we.order_id = o.id), 0),
		       COALESCE((SELECT SUM(we.total_cents) FROM work_entries we WHERE we.order_id = o.id), 0)
		FROM orders o
		JOIN work_profiles wp ON wp.id = o.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE o.id = ? AND wp.user_id = ?
	`, orderID, userID)

	ord, err := scanOrder(row, today)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}

	histRows, err := s.db.QueryContext(ctx, `
		SELECT id, order_id, from_status, to_status, comment, changed_at
		FROM order_status_history
		WHERE order_id = ?
		ORDER BY id DESC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order status history: %w", err)
	}
	defer histRows.Close()

	var history []StatusHistoryItem
	for histRows.Next() {
		var h StatusHistoryItem
		if err := histRows.Scan(&h.ID, &h.OrderID, &h.FromStatus, &h.ToStatus, &h.Comment, &h.ChangedAt); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	if history == nil {
		history = []StatusHistoryItem{}
	}

	return &OrderDetail{Order: ord, History: history}, nil
}

func (s *Service) Create(ctx context.Context, userID int64, input CreateInput) (*OrderDetail, error) {
	if input.ProfileID <= 0 {
		return nil, model.NewValidationError("выберите рабочий профиль")
	}
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, model.NewValidationError("название заказа обязательно")
	}

	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = StatusNew
	}
	if !IsValidStatus(status) {
		return nil, model.NewValidationError("недопустимый статус заказа")
	}

	var deadline sql.NullString
	if input.Deadline != nil && strings.TrimSpace(*input.Deadline) != "" {
		d, err := model.ValidateDate(*input.Deadline)
		if err != nil {
			return nil, err
		}
		deadline = sql.NullString{String: d, Valid: true}
	}

	var priceCents sql.NullInt64
	if input.Price != nil {
		if *input.Price < 0 {
			return nil, model.NewValidationError("стоимость заказа не может быть отрицательной")
		}
		priceCents = sql.NullInt64{Int64: model.RoundCents(*input.Price), Valid: true}
	}

	customMap := input.CustomFields
	if customMap == nil {
		customMap = map[string]string{}
	}
	customBytes, err := json.Marshal(customMap)
	if err != nil {
		return nil, fmt.Errorf("marshal custom fields: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create order tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	clientName := strings.TrimSpace(input.ClientName)
	contactInfo := strings.TrimSpace(input.ContactInfo)
	clientID, err := upsertClientTx(ctx, tx, input.ProfileID, clientName, contactInfo)
	if err != nil {
		return nil, err
	}

	var closedAt sql.NullString
	if status == StatusCompleted || status == StatusCancelled {
		closedAt = sql.NullString{String: time.Now().UTC().Format(time.RFC3339), Valid: true}
	}

	cur := strings.ToUpper(strings.TrimSpace(input.Currency))
	res, err := tx.ExecContext(ctx, `
		INSERT INTO orders (profile_id, client_id, title, client_name, contact_info, description, deadline, price_cents, currency, status, comments, custom_fields_json, closed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, input.ProfileID, clientID, title, clientName, contactInfo, strings.TrimSpace(input.Description), deadline, priceCents, cur, status, strings.TrimSpace(input.Comments), string(customBytes), closedAt)
	if err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}
	orderID, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("order last insert id: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, from_status, to_status, comment)
		VALUES (?, '', ?, 'Создание заказа')
	`, orderID, status); err != nil {
		return nil, fmt.Errorf("insert initial order history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create order: %w", err)
	}
	return s.GetDetail(ctx, userID, orderID)
}

func (s *Service) Update(ctx context.Context, userID, orderID int64, input UpdateInput) (*OrderDetail, error) {
	detail, err := s.GetDetail(ctx, userID, orderID)
	if err != nil {
		return nil, err
	}
	existing := detail.Order

	title := existing.Title
	if input.Title != nil {
		title = strings.TrimSpace(*input.Title)
		if title == "" {
			return nil, model.NewValidationError("название заказа не может быть пустым")
		}
	}

	clientName := existing.ClientName
	if input.ClientName != nil {
		clientName = strings.TrimSpace(*input.ClientName)
	}
	contactInfo := existing.ContactInfo
	if input.ContactInfo != nil {
		contactInfo = strings.TrimSpace(*input.ContactInfo)
	}
	description := existing.Description
	if input.Description != nil {
		description = strings.TrimSpace(*input.Description)
	}
	comments := existing.Comments
	if input.Comments != nil {
		comments = strings.TrimSpace(*input.Comments)
	}

	var deadline sql.NullString
	if existing.Deadline != nil {
		deadline = sql.NullString{String: *existing.Deadline, Valid: true}
	}
	if input.ClearDeadln {
		deadline = sql.NullString{}
	} else if input.Deadline != nil {
		trimmed := strings.TrimSpace(*input.Deadline)
		if trimmed == "" {
			deadline = sql.NullString{}
		} else {
			d, err := model.ValidateDate(trimmed)
			if err != nil {
				return nil, err
			}
			deadline = sql.NullString{String: d, Valid: true}
		}
	}

	var priceCents sql.NullInt64
	if existing.PriceCents != nil {
		priceCents = sql.NullInt64{Int64: *existing.PriceCents, Valid: true}
	}
	if input.ClearPrice {
		priceCents = sql.NullInt64{}
	} else if input.Price != nil {
		if *input.Price < 0 {
			return nil, model.NewValidationError("стоимость заказа не может быть отрицательной")
		}
		priceCents = sql.NullInt64{Int64: model.RoundCents(*input.Price), Valid: true}
	}

	nextStatus := existing.Status
	if input.Status != nil {
		st := strings.TrimSpace(*input.Status)
		if !IsValidStatus(st) {
			return nil, model.NewValidationError("недопустимый статус заказа")
		}
		nextStatus = st
	}

	customMap := existing.CustomFields
	if input.CustomFields != nil {
		customMap = input.CustomFields
	}
	if customMap == nil {
		customMap = map[string]string{}
	}
	customBytes, err := json.Marshal(customMap)
	if err != nil {
		return nil, err
	}

	var closedAt sql.NullString
	if existing.ClosedAt != nil {
		closedAt = sql.NullString{String: *existing.ClosedAt, Valid: true}
	}
	if nextStatus == StatusCompleted || nextStatus == StatusCancelled {
		if !closedAt.Valid || nextStatus != existing.Status {
			closedAt = sql.NullString{String: time.Now().UTC().Format(time.RFC3339), Valid: true}
		}
	} else {
		closedAt = sql.NullString{}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update order tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	clientID, err := upsertClientTx(ctx, tx, existing.ProfileID, clientName, contactInfo)
	if err != nil {
		return nil, err
	}

	cur := existing.Currency
	if input.Currency != nil {
		if c := strings.ToUpper(strings.TrimSpace(*input.Currency)); c != "" {
			cur = c
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET client_id = ?, title = ?, client_name = ?, contact_info = ?, description = ?,
		    deadline = ?, price_cents = ?, currency = ?, status = ?, comments = ?, custom_fields_json = ?,
		    closed_at = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, clientID, title, clientName, contactInfo, description, deadline, priceCents, cur, nextStatus, comments, string(customBytes), closedAt, orderID); err != nil {
		return nil, fmt.Errorf("update order: %w", err)
	}

	if nextStatus != existing.Status {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_status_history (order_id, from_status, to_status, comment)
			VALUES (?, ?, ?, ?)
		`, orderID, existing.Status, nextStatus, strings.TrimSpace(input.StatusNote)); err != nil {
			return nil, fmt.Errorf("insert status history: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update order: %w", err)
	}
	return s.GetDetail(ctx, userID, orderID)
}

func (s *Service) UpdateStatus(ctx context.Context, userID, orderID int64, status, comment string) (*OrderDetail, error) {
	return s.Update(ctx, userID, orderID, UpdateInput{
		Status:     &status,
		StatusNote: comment,
	})
}

func (s *Service) SetPaid(ctx context.Context, userID, orderID int64, paid bool) (*OrderDetail, error) {
	if _, err := s.GetDetail(ctx, userID, orderID); err != nil {
		return nil, err
	}
	if paid {
		_, err := s.db.ExecContext(ctx, `
			UPDATE orders
			SET is_paid = 1, paid_at = COALESCE(paid_at, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, orderID)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.db.ExecContext(ctx, `
			UPDATE orders
			SET is_paid = 0, paid_at = NULL, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = ?
		`, orderID)
		if err != nil {
			return nil, err
		}
	}
	return s.GetDetail(ctx, userID, orderID)
}

func (s *Service) Delete(ctx context.Context, userID, orderID int64) error {
	if _, err := s.GetDetail(ctx, userID, orderID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM orders WHERE id = ?`, orderID); err != nil {
		return fmt.Errorf("delete order: %w", err)
	}
	return nil
}

func (s *Service) ListClients(ctx context.Context, userID, profileID int64) ([]Client, error) {
	if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, profile_id, name, contact_info, notes, created_at
		FROM clients
		WHERE profile_id = ?
		ORDER BY name ASC
	`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	defer rows.Close()

	result := []Client{}
	for rows.Next() {
		var c Client
		if err := rows.Scan(&c.ID, &c.ProfileID, &c.Name, &c.ContactInfo, &c.Notes, &c.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func upsertClientTx(ctx context.Context, tx *sql.Tx, profileID int64, name, contact string) (sql.NullInt64, error) {
	if name == "" {
		return sql.NullInt64{}, nil
	}
	var existingID int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM clients WHERE profile_id = ? AND name = ? LIMIT 1`, profileID, name).Scan(&existingID)
	if err == nil {
		if contact != "" {
			_, _ = tx.ExecContext(ctx, `UPDATE clients SET contact_info = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, contact, existingID)
		}
		return sql.NullInt64{Int64: existingID, Valid: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return sql.NullInt64{}, fmt.Errorf("lookup client: %w", err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO clients (profile_id, name, contact_info) VALUES (?, ?, ?)`, profileID, name, contact)
	if err != nil {
		return sql.NullInt64{}, fmt.Errorf("insert client: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return sql.NullInt64{}, err
	}
	return sql.NullInt64{Int64: id, Valid: true}, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrder(r rowScanner, today string) (Order, error) {
	var o Order
	var clientID, priceCents sql.NullInt64
	var paidInt int
	var deadline, paidAt, closedAt sql.NullString
	var customJSON string
	if err := r.Scan(
		&o.ID, &o.ProfileID, &o.ProfileName, &clientID, &o.Title, &o.ClientName, &o.ContactInfo,
		&o.Description, &deadline, &priceCents, &o.Currency, &o.Status, &o.Comments, &customJSON,
		&paidInt, &paidAt, &o.CreatedAt, &o.UpdatedAt, &closedAt,
		&o.WorkEntriesCount, &o.WorkEntriesTotalCent,
	); err != nil {
		return Order{}, err
	}
	o.IsPaid = paidInt != 0
	if paidAt.Valid && paidAt.String != "" {
		o.PaidAt = &paidAt.String
	}
	if clientID.Valid {
		o.ClientID = &clientID.Int64
	}
	if deadline.Valid && deadline.String != "" {
		o.Deadline = &deadline.String
		if deadline.String < today && (o.Status == StatusNew || o.Status == StatusInProgress || o.Status == StatusPending) {
			o.IsOverdue = true
		}
	}
	if priceCents.Valid {
		o.PriceCents = &priceCents.Int64
		p := model.CentsToFloat(priceCents.Int64)
		o.Price = &p
	}
	if closedAt.Valid && closedAt.String != "" {
		o.ClosedAt = &closedAt.String
	}
	o.CustomFields = map[string]string{}
	_ = json.Unmarshal([]byte(customJSON), &o.CustomFields)
	o.WorkEntriesTotal = model.CentsToFloat(o.WorkEntriesTotalCent)
	return o, nil
}
