package model

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrValidation   = errors.New("validation failed")
	ErrConflict     = errors.New("conflict")
)

// ValidationError wraps a human-readable validation message.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }
func (e ValidationError) Unwrap() error { return ErrValidation }

// NewValidationError creates a typed validation error.
func NewValidationError(msg string) error {
	return ValidationError{Message: msg}
}

// ConflictError wraps a human-readable conflict message (HTTP 409).
type ConflictError struct {
	Message string
}

func (e ConflictError) Error() string { return e.Message }
func (e ConflictError) Unwrap() error { return ErrConflict }

// NewConflictError creates a typed conflict error.
func NewConflictError(msg string) error {
	return ConflictError{Message: msg}
}

// RoundCents converts a decimal currency amount into integer minor units (kopecks/cents).
func RoundCents(amount float64) int64 {
	return int64(math.Round(amount * 100.0))
}

// CentsToFloat converts integer minor units into decimal currency units rounded to 2 places.
func CentsToFloat(cents int64) float64 {
	return math.Round(float64(cents)) / 100.0
}

// CalcWorkTotalCents multiplies quantity by unit price cents with half-away-from-zero rounding.
func CalcWorkTotalCents(quantity float64, unitPriceCents int64) int64 {
	return int64(math.Round(quantity * float64(unitPriceCents)))
}

// MonthBounds validates YYYY-MM and returns inclusive start and end dates (YYYY-MM-01 .. YYYY-MM-lastDay).
func MonthBounds(yearMonth string) (startDate string, endDate string, normalized string, err error) {
	yearMonth = strings.TrimSpace(yearMonth)
	if yearMonth == "" {
		now := time.Now()
		yearMonth = now.Format("2006-01")
	}
	t, parseErr := time.Parse("2006-01", yearMonth)
	if parseErr != nil {
		return "", "", "", NewValidationError("некорректный месяц, ожидается формат YYYY-MM")
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	return first.Format("2006-01-02"), last.Format("2006-01-02"), first.Format("2006-01"), nil
}

// PrevMonth returns the previous calendar month in YYYY-MM format.
func PrevMonth(yearMonth string) (string, error) {
	t, err := time.Parse("2006-01", yearMonth)
	if err != nil {
		return "", NewValidationError("некорректный месяц, ожидается формат YYYY-MM")
	}
	return t.AddDate(0, -1, 0).Format("2006-01"), nil
}

// ValidateDate validates a YYYY-MM-DD date string.
func ValidateDate(dateStr string) (string, error) {
	dateStr = strings.TrimSpace(dateStr)
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return "", NewValidationError("некорректная дата, ожидается формат YYYY-MM-DD")
	}
	return t.Format("2006-01-02"), nil
}

// CurrencySymbol returns the display symbol for a currency code.
// The stored code stays ISO (BYN/USD/EUR/RUB); only display uses the sign:
// BYN renders the Belarusian ruble sign - Cyrillic letter Be with a long
// stroke overlay (the sign has no dedicated Unicode codepoint; the PWA uses
// a bundled webfont glyph traced from the official sign image instead).
func CurrencySymbol(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "BYN", "BLR":
		return "\u0411\u0336"
	case "USD":
		return "$"
	case "EUR":
		return "\u20ac"
	case "RUB":
		return "\u20bd"
	case "GBP":
		return "\u00a3"
	case "PLN":
		return "z\u0142"
	case "UAH":
		return "\u20b4"
	case "KZT":
		return "\u20b8"
	case "GEL":
		return "\u20be"
	case "USDT":
		return "\u20ae"
	case "":
		return "\u0411\u0336"
	default:
		return strings.ToUpper(strings.TrimSpace(code))
	}
}

// MaskToken masks a secret token leaving only its last 4 characters visible.
func MaskToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 6 {
		return "***"
	}
	return fmt.Sprintf("***...%s", token[len(token)-4:])
}

// DefaultCalendarCountry is used when neither OBOL_CALENDAR_COUNTRY nor app_settings configures one.
const DefaultCalendarCountry = "by"

// NormalizeCalendarCountry validates and normalizes a production calendar country code.
// Allowed values: "" (unset), "off" (disabled), or a 2-letter lowercase ISO code (e.g. "by", "ru", "kz").
func NormalizeCalendarCountry(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" || v == "off" {
		return v, nil
	}
	if len(v) != 2 || v[0] < 'a' || v[0] > 'z' || v[1] < 'a' || v[1] > 'z' {
		return "", NewValidationError("код страны календаря должен состоять из 2 латинских букв (например by, ru, kz, ua) или быть off")
	}
	return v, nil
}

// ResolveCalendarCountry resolves the effective production calendar country with precedence:
// environment variable (OBOL_CALENDAR_COUNTRY) -> UI app_settings -> default ("by").
func ResolveCalendarCountry(envVal, dbVal string) (country, source string) {
	if v, err := NormalizeCalendarCountry(envVal); err == nil && v != "" {
		return v, "env"
	}
	if v, err := NormalizeCalendarCountry(dbVal); err == nil && v != "" {
		return v, "settings"
	}
	return DefaultCalendarCountry, "default"
}

