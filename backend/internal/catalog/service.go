package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/avpdev/obol/internal/model"
	"github.com/avpdev/obol/internal/profiles"
)

type WorkType struct {
	ID             int64   `json:"id"`
	ProfileID      int64   `json:"profile_id"`
	ProfileName    string  `json:"profile_name"`
	Name           string  `json:"name"`
	Unit           string  `json:"unit"`
	UnitPrice      float64 `json:"unit_price"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	Currency       string  `json:"currency"`
	Description    string  `json:"description"`
	IsActive       bool    `json:"is_active"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type UpsertInput struct {
	ProfileID   int64    `json:"profile_id"`
	Name        string   `json:"name"`
	Unit        string   `json:"unit"`
	UnitPrice   *float64 `json:"unit_price,omitempty"`
	Currency    string   `json:"currency,omitempty"`
	Description *string  `json:"description,omitempty"`
	IsActive    *bool    `json:"is_active,omitempty"`
}

type Service struct {
	db       *sql.DB
	profiles *profiles.Service
}

func NewService(db *sql.DB, profilesSvc *profiles.Service) *Service {
	return &Service{db: db, profiles: profilesSvc}
}

func (s *Service) List(ctx context.Context, userID, profileID int64, activeOnly bool) ([]WorkType, error) {
	if profileID > 0 {
		if err := s.profiles.VerifyOwnership(ctx, userID, profileID); err != nil {
			return nil, err
		}
	}

	query := `
		SELECT wt.id, wt.profile_id, wp.name, wt.name, wt.unit, wt.unit_price_cents,
		       CASE WHEN wt.currency <> '' THEN wt.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       wt.description, wt.is_active, wt.created_at, wt.updated_at
		FROM work_types wt
		JOIN work_profiles wp ON wp.id = wt.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wp.user_id = ?
	`
	args := []any{userID}
	if profileID > 0 {
		query += ` AND wt.profile_id = ?`
		args = append(args, profileID)
	}
	if activeOnly {
		query += ` AND wt.is_active = 1`
	}
	query += ` ORDER BY wp.sort_order ASC, wt.is_active DESC, wt.id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list work types: %w", err)
	}
	defer rows.Close()

	result := []WorkType{}
	for rows.Next() {
		wt, err := scanWorkType(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, wt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate work types: %w", err)
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, userID, workTypeID int64) (*WorkType, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT wt.id, wt.profile_id, wp.name, wt.name, wt.unit, wt.unit_price_cents,
		       CASE WHEN wt.currency <> '' THEN wt.currency ELSE COALESCE(json_extract(ps.payment_rules_json, '$.currency'), 'BYN') END,
		       wt.description, wt.is_active, wt.created_at, wt.updated_at
		FROM work_types wt
		JOIN work_profiles wp ON wp.id = wt.profile_id
		LEFT JOIN profile_settings ps ON ps.profile_id = wp.id
		WHERE wt.id = ? AND wp.user_id = ?
	`, workTypeID, userID)

	wt, err := scanWorkType(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get work type: %w", err)
	}
	return &wt, nil
}

func (s *Service) Create(ctx context.Context, userID int64, input UpsertInput) (*WorkType, error) {
	if input.ProfileID <= 0 {
		return nil, model.NewValidationError("выберите рабочий профиль")
	}
	if err := s.profiles.VerifyOwnership(ctx, userID, input.ProfileID); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	unit := strings.TrimSpace(input.Unit)
	if name == "" {
		return nil, model.NewValidationError("название вида работы обязательно")
	}
	if unit == "" {
		return nil, model.NewValidationError("единица измерения обязательна")
	}
	if input.UnitPrice == nil || *input.UnitPrice < 0 {
		return nil, model.NewValidationError("стоимость единицы должна быть >= 0")
	}

	priceCents := model.RoundCents(*input.UnitPrice)
	isActive := 1
	if input.IsActive != nil && !*input.IsActive {
		isActive = 0
	}

	cur := strings.ToUpper(strings.TrimSpace(input.Currency))
	desc := ""
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO work_types (profile_id, name, unit, unit_price_cents, currency, description, is_active)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, input.ProfileID, name, unit, priceCents, cur, desc, isActive)
	if err != nil {
		return nil, fmt.Errorf("insert work type: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("work type last insert id: %w", err)
	}
	return s.Get(ctx, userID, id)
}

func (s *Service) Update(ctx context.Context, userID, workTypeID int64, input UpsertInput) (*WorkType, error) {
	existing, err := s.Get(ctx, userID, workTypeID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = existing.Name
	}
	unit := strings.TrimSpace(input.Unit)
	if unit == "" {
		unit = existing.Unit
	}
	priceCents := existing.UnitPriceCents
	if input.UnitPrice != nil {
		if *input.UnitPrice < 0 {
			return nil, model.NewValidationError("стоимость единицы должна быть >= 0")
		}
		priceCents = model.RoundCents(*input.UnitPrice)
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	activeInt := 0
	if isActive {
		activeInt = 1
	}

	cur := strings.ToUpper(strings.TrimSpace(input.Currency))
	if cur == "" {
		cur = existing.Currency
	}

	desc := existing.Description
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}

	// Tariff updates apply only to future work_entries; historical rows keep their own snapshots.
	if _, err := s.db.ExecContext(ctx, `
		UPDATE work_types
		SET name = ?, unit = ?, unit_price_cents = ?, currency = ?, description = ?, is_active = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, name, unit, priceCents, cur, desc, activeInt, workTypeID); err != nil {
		return nil, fmt.Errorf("update work type: %w", err)
	}
	return s.Get(ctx, userID, workTypeID)
}

func (s *Service) SetActive(ctx context.Context, userID, workTypeID int64, active bool) (*WorkType, error) {
	if _, err := s.Get(ctx, userID, workTypeID); err != nil {
		return nil, err
	}
	activeInt := 0
	if active {
		activeInt = 1
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE work_types
		SET is_active = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, activeInt, workTypeID); err != nil {
		return nil, fmt.Errorf("toggle work type active: %w", err)
	}
	return s.Get(ctx, userID, workTypeID)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanWorkType(r rowScanner) (WorkType, error) {
	var wt WorkType
	var activeInt int
	if err := r.Scan(
		&wt.ID, &wt.ProfileID, &wt.ProfileName, &wt.Name, &wt.Unit, &wt.UnitPriceCents,
		&wt.Currency, &wt.Description, &activeInt, &wt.CreatedAt, &wt.UpdatedAt,
	); err != nil {
		return WorkType{}, err
	}
	wt.IsActive = activeInt != 0
	wt.UnitPrice = model.CentsToFloat(wt.UnitPriceCents)
	return wt, nil
}
