package validator

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/shopspring/decimal"
)

var (
	validate         *validator.Validate
	digitRegex       = regexp.MustCompile(`\d`)
	specialCharRegex = regexp.MustCompile(`[^\w\s]`)
	lowerRegex       = regexp.MustCompile(`[a-z]`)
	upperRegex       = regexp.MustCompile(`[A-Z]`)
	tickerRegex      = regexp.MustCompile(`^[A-Za-z0-9.\-]{1,20}$`)
)

func init() {
	validate = validator.New()
	_ = validate.RegisterValidation("password", password)
	_ = validate.RegisterValidation("date", date)
	_ = validate.RegisterValidation("decimal", decimalValidator)
	_ = validate.RegisterValidation("ticker", tickerValidator)

	validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := fld.Tag.Get("json")
		if name == "-" {
			return ""
		}

		if idx := strings.Index(name, ","); idx != -1 {
			name = name[:idx]
		}

		if name == "" {
			name = fld.Tag.Get("query")
			if idx := strings.Index(name, ","); idx != -1 {
				name = name[:idx]
			}
		}

		return name
	})
}

type ValidationErrResponse struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func ValidateRequest(data any) []ValidationErrResponse {
	var validationErrors []ValidationErrResponse

	err := validate.Struct(data)
	if err == nil {
		return validationErrors
	}

	var errs validator.ValidationErrors
	if errors.As(err, &errs) {
		for _, fe := range errs {
			validationErrors = append(validationErrors, ValidationErrResponse{
				Field:   fe.Field(),
				Message: formatValidationMessage(fe),
			})
		}
	}

	return validationErrors
}

func formatValidationMessage(fe validator.FieldError) string {
	field := fe.Field()
	param := fe.Param()

	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", field)
	case "email":
		return fmt.Sprintf("%s must be a valid email address", field)
	case "max":
		return fmt.Sprintf("%s must be at most %s characters", field, param)
	case "min":
		return fmt.Sprintf("%s must be at least %s", field, param)
	case "gte":
		return fmt.Sprintf("%s must be greater than or equal to %s", field, param)
	case "lte":
		return fmt.Sprintf("%s must be less than or equal to %s", field, param)
	case "gt":
		return fmt.Sprintf("%s must be greater than %s", field, param)
	case "lt":
		return fmt.Sprintf("%s must be less than %s", field, param)
	case "number":
		return fmt.Sprintf("%s must be a valid number", field)
	case "oneof":
		return fmt.Sprintf("%s must be one of: %s", field, strings.Join(strings.Fields(param), ", "))
	case "datetime":
		return fmt.Sprintf("%s must match format %s", field, param)
	case "date":
		format := param
		if format == "" {
			format = "YYYY-MM"
		}
		return fmt.Sprintf("%s must be a valid date in format %s", field, format)
	case "password":
		return "password must be 8-72 characters and include uppercase, lowercase, number, and special character"
	case "ticker":
		return fmt.Sprintf("%s must be 1-20 characters using only letters, numbers, dots, or hyphens", field)
	case "decimal":
		switch param {
		case "gt=0", "positive":
			return fmt.Sprintf("%s must be greater than 0", field)
		case "gte=0":
			return fmt.Sprintf("%s must be greater than or equal to 0", field)
		case "lt=0":
			return fmt.Sprintf("%s must be less than 0", field)
		case "lte=0":
			return fmt.Sprintf("%s must be less than or equal to 0", field)
		default:
			return fmt.Sprintf("%s must be a valid decimal number", field)
		}
	default:
		return fmt.Sprintf("%s is invalid", field)
	}
}

func password(fl validator.FieldLevel) bool {
	password := fl.Field().String()

	if password != "" {
		if len(password) < 8 || len(password) > 72 {
			return false
		}
		hasDigit := digitRegex.MatchString(password)
		hasSpecialChar := specialCharRegex.MatchString(password)
		hasLower := lowerRegex.MatchString(password)
		hasUpper := upperRegex.MatchString(password)

		return hasDigit && hasSpecialChar && hasLower && hasUpper
	}

	return true
}

func tickerValidator(fl validator.FieldLevel) bool {
	val := fl.Field().String()
	if val == "" {
		return true
	}
	return tickerRegex.MatchString(val)
}

func date(fl validator.FieldLevel) bool {
	val := fl.Field().String()
	if val == "" {
		return true
	}

	param := fl.Param()
	if param == "" {
		param = "YYYY-MM"
	}

	layout := param
	layout = strings.ReplaceAll(layout, "YYYY", "2006")
	layout = strings.ReplaceAll(layout, "MM", "01")
	layout = strings.ReplaceAll(layout, "DD", "02")

	t, err := time.Parse(layout, val)
	if err != nil {
		return false
	}

	if t.Year() < 1970 {
		return false
	}

	return true
}

func decimalValidator(fl validator.FieldLevel) bool {
	field := fl.Field()

	var d decimal.Decimal

	switch v := field.Interface().(type) {
	case decimal.Decimal:
		d = v
	case *decimal.Decimal:
		if v == nil {
			return true
		}
		d = *v
	case string:
		if v == "" {
			return true
		}
		parsed, err := decimal.NewFromString(v)
		if err != nil {
			return false
		}
		d = parsed
	default:
		if field.Kind() == reflect.String {
			str := field.String()
			if str == "" {
				return true
			}
			parsed, err := decimal.NewFromString(str)
			if err != nil {
				return false
			}
			d = parsed
		} else {
			return false
		}
	}

	param := fl.Param()
	switch param {
	case "gt=0", "positive":
		return d.GreaterThan(decimal.Zero)
	case "gte=0":
		return d.GreaterThanOrEqual(decimal.Zero)
	case "lt=0":
		return d.LessThan(decimal.Zero)
	case "lte=0":
		return d.LessThanOrEqual(decimal.Zero)
	default:
		return true
	}
}
